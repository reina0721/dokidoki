//go:build !dokidoki_independent_store

package api_test

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/profileprojection"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestLegacyProfileFragmentsPreserveAuthorMatchAndMissingRows(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	p := profileprojection.New(t, mongoadapters.Database{DB: db})
	if _, err := db.Collection("user-infos").InsertOne(ctx, bson.M{"uid": float64(11), "UUID": "profile", "username": "name", "userNickname": "nick", "avatar": "avatar", "gender": "x", "internalExample": "hidden"}); err != nil {
		t.Fatal(err)
	}
	rows := db.Collection("rows")
	if _, err := rows.InsertMany(ctx, []bson.M{{"order": 1, "UUID": "profile", "uploaderId": int64(11)}, {"order": 2, "UUID": "missing", "uploaderId": float64(0)}, {"order": 3, "UUID": "profile", "uploaderId": float64(11)}}); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []struct {
		name  string
		join  bson.M
		alias string
	}{{"uuid", p.LookupByUUID("UUID", "public"), "public"}, {"historical numeric", p.LookupByUID("uploaderId", "owner"), "owner"}, {"pending uploader", p.PendingUploaderLookup(), "authors"}} {
		t.Run(fixture.name, func(t *testing.T) {
			cur, err := rows.Aggregate(ctx, bson.A{bson.M{"$sort": bson.M{"order": 1}}, fixture.join, bson.M{"$project": bson.M{"order": 1, "joined": bson.M{"$size": "$" + fixture.alias}, "first": bson.M{"$first": "$" + fixture.alias}}}})
			if err != nil {
				t.Fatal(err)
			}
			defer cur.Close(ctx)
			var result []struct {
				Order, Joined int
				First         bson.M
			}
			if err := cur.All(ctx, &result); err != nil {
				t.Fatal(err)
			}
			if len(result) != 3 || result[0].Joined != 1 || result[1].Joined != 0 || result[2].Joined != 1 || result[0].First["username"] != "name" {
				t.Fatalf("join changed cardinality or type compatibility: %v", result)
			}
			if fixture.name == "pending uploader" && (result[0].First["id"] == nil || result[0].First["internalExample"] != nil) {
				t.Fatal(result[0])
			}
		})
	}
	cur, err := rows.Aggregate(ctx, p.RBACInfoProjection())
	if err != nil {
		t.Fatal(err)
	}
	defer cur.Close(ctx)
	var found []bson.M
	if err = cur.All(ctx, &found); err != nil || len(found) != 2 {
		t.Fatalf("RBAC must drop missing profiles: %v %v", found, err)
	}
	sender, err := p.CommentSender(ctx, 11)
	if err != nil || sender["username"] != "name" || sender["gender"] != "x" || sender["internalExample"] != nil {
		t.Fatal(sender, err)
	}
	if err := p.CheckUploader(ctx, "profile"); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckUploader(ctx, "missing"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatal(err)
	}
}
