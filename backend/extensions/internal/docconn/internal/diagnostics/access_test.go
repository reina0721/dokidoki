package diagnostics_test

import (
	"crypto/rand"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn/internal/diagnostics"
	"reflect"
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/historyinspections"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestRealHistoryOwnerInspectsLegacyWatchDayWithReadRole(t *testing.T) {
	rs := mongotest.StartAuthReplica(t)
	db := rs.Admin.Database("legacy_fixture")
	ctx := rs.Context
	watch := db.Collection("video-watch-records")
	history := db.Collection("browsing-histories")
	keys := bson.D{{Key: "UUID", Value: -1}, {Key: "videoId", Value: 1}, {Key: "watchDate", Value: -1}}
	if _, err := watch.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: keys, Options: options.Index().SetName("old_private_name").SetUnique(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err := watch.InsertOne(ctx, bson.M{"UUID": "private-viewer", "videoId": float64(11), "watchDateTime": int64(1770000000000)}); err != nil {
		t.Fatal(err)
	}
	if _, err := history.InsertMany(ctx, []bson.M{{"uid": int64(9), "category": "video", "id": "11"}, {"uid": float64(7), "category": "video", "id": int32(11)}}); err != nil {
		t.Fatal(err)
	}
	password := rand.Text()
	if err := db.RunCommand(ctx, bson.D{{Key: "createUser", Value: "inspector"}, {Key: "pwd", Value: password}, {Key: "roles", Value: bson.A{"read"}}}).Err(); err != nil {
		t.Fatal("could not provision fixture reader")
	}
	reader := rs.Client(t, db.Name(), "inspector", password).Database(db.Name())
	selected := historyinspections.Owner(t, historyinspections.Inputs{Connection: docconn.New(func() *mongo.Database { return reader })})
	before, err := watch.Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out, err := selected.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check := func(id, class, field, typ string, n int64) {
		t.Helper()
		if x, ok := diagnostics.FindingCount(out, id, class, field, typ); !ok || x != n {
			t.Fatalf("unexpected count for %s %s %s %s", id, class, field, typ)
		}
	}
	check("history.historical-day", "legacy.present", "", "", 1)
	check("history.historical-day", "constraint.full-unique", "", "", 1)
	check("history.historical-day", "data.bson-type", "watchDate", "missing", 1)
	check("history.watch-time", "data.bson-type", "watchDateTime", "long", 1)
	check("history.filter", "data.bson-type", "id", "int", 1)
	check("history.filter", "data.bson-type", "id", "string", 1)
	check("history.filter", "index.missing-definition", "", "", 1)
	after, err := watch.Indexes().ListSpecifications(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("historical indexes changed", err)
	}
	directDenied := func(err error) {
		t.Helper()
		var cmd mongo.ServerError
		if !errors.As(err, &cmd) || !cmd.HasErrorCode(13) {
			t.Fatal("write permission unexpectedly available")
		}
	}
	_, err = reader.Collection(history.Name()).InsertOne(ctx, bson.M{"x": 1})
	directDenied(err)
	_, err = reader.Collection(history.Name()).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "x", Value: 1}}})
	directDenied(err)
	outside := historyinspections.Owner(t, historyinspections.Inputs{Connection: docconn.New(func() *mongo.Database { return reader.Client().Database("outside_reader_grant") })})
	out, err = outside.Inspect(ctx)
	if !errors.Is(err, diagnostics.AccessDenied) || out != nil {
		t.Fatal("partial report or unsanitized authorization failure")
	}
	if n, err := history.CountDocuments(ctx, bson.M{}); err != nil || n != 2 {
		t.Fatal("diagnostic changed data")
	}
}
