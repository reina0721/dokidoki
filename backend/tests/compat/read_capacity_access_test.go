package compat_test

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// The generated host performs its existing write-bearing setup with its own
// database credentials. Downgrade only this disposable user after initialization.
func TestCapacityReadsNeedNoWritePrivilegeAfterSetup(t *testing.T) {
	replica := mongotest.StartAuthReplica(t)
	ctx := replica.Context
	db := replica.Admin.Database("capacity_fixture")
	password := rand.Text()
	const user = "capacity_client"
	cmd := bson.D{{Key: "createUser", Value: user}, {Key: "pwd", Value: password}, {Key: "roles", Value: bson.A{"readWrite"}}}
	if err := db.RunCommand(ctx, cmd).Err(); err != nil {
		t.Fatal("failed to provision test user")
	}
	for coll, row := range map[string]bson.M{
		"user-auths":         {"UUID": "viewer", "uid": 7, "token": "fixture", "roles": bson.A{"reviewer"}},
		"user-infos":         {"UUID": "viewer", "uid": 7, "username": "Fixture"},
		"rbac-roles":         {"roleName": "reviewer", "apiPathPermissions": bson.A{"/video/pending"}},
		"videos":             {"videoId": 5, "title": "Fixture", "uploaderId": 7, "pendingReview": true, "editDateTime": 10},
		"browsing-histories": {"uid": 7, "category": "video", "id": "5", "lastUpdateDateTime": 4},
		"favorites":          {"favoritesId": 1, "creator": 7, "favoritesTitle": "Fixture"},
		"blocklists":         {"operatorUUID": "viewer", "type": "keyword", "value": "absent", "createDateTime": 0},
		"video-comments":     {"videoId": 5, "commentRoute": "5.1", "commentIndex": 1, "UUID": "viewer", "uid": 7, "text": "visible"},
	} {
		if _, err := db.Collection(coll).InsertOne(ctx, row); err != nil {
			t.Fatal("failed to seed", coll)
		}
	}
	srv, stop := fixtures.OpenWithURI(t, "dev", db, replica.CredentialURI(db.Name(), user, password), nil)
	defer stop()
	type scenario struct {
		path, list string
		rows       int
	}
	cases := []scenario{
		{"/history/filter?videoTitle=iXt", "result", 1},
		{"/favorites", "result", 1},
		{"/video/pending", "videos", 1},
		{"/block/list?type=keyword&page=1&pageSize=1", "result", 1},
		{"/video/comment?videoId=5&page=1&pageSize=1", "videoCommentList", 1},
		{"/video/comment?videoId=5&page=128&pageSize=1", "videoCommentList", 0},
	}
	read := func(tc scenario) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "uid=7; uuid=viewer; token=fixture")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		rows, ok := result[tc.list].([]any)
		if res.StatusCode != http.StatusOK || result["success"] != true || !ok || len(rows) != tc.rows {
			t.Fatalf("route %s unexpected result/status", tc.path)
		}
		return result
	}
	before := make([]map[string]any, len(cases))
	for i, tc := range cases {
		before[i] = read(tc)
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "updateUser", Value: user}, {Key: "roles", Value: bson.A{"read"}}}).Err(); err != nil {
		t.Fatal("failed to restrict fixture user")
	}
	reader := replica.Client(t, db.Name(), user, password).Database(db.Name())
	denied := func(err error) {
		t.Helper()
		var e mongo.CommandError
		if !errors.As(err, &e) || e.Code != 13 {
			t.Fatal("expected Mongo Unauthorized")
		}
	}
	_, err := reader.Collection("favorites").InsertOne(ctx, bson.M{"favoritesId": 2, "creator": 7})
	denied(err)
	_, err = reader.Collection("favorites").Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "read_only_canary", Value: 1}}})
	denied(err)
	adapter := mongoadapters.Adapters()
	if err := adapter.EnsureReadIndex(ctx, reader.Collection("favorites"), "read_only_canary"); err != nil {
		t.Fatal("an optional index prevented a read-only deployment from reading")
	}
	specs, err := reader.Collection("favorites").Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		if spec.Name == "read_only_canary_1" {
			t.Fatal("optional setup bypassed the caller's privileges")
		}
	}
	denied(adapter.EnsureReadIndex(ctx, reader.Client().Database("outside_fixture_grant").Collection("markers"), "key"))
	for i, tc := range cases {
		if !reflect.DeepEqual(read(tc), before[i]) {
			t.Fatalf("read-only response changed for %s", tc.path)
		}
	}
}
