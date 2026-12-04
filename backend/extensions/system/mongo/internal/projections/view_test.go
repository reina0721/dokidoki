package projections

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestReadExportIsBoundToOneSourceAndFieldSet(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := db.Collection("source")
	if _, err := source.InsertOne(ctx, bson.M{"public": "yes", "private": "not exposed"}); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 3)
	for range 3 {
		go func() { results <- Ensure(ctx, db, "public_v1", source.Name(), "public") }()
	}
	for range 3 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	var projected bson.M
	if err := db.Collection("public_v1").FindOne(ctx, bson.M{}).Decode(&projected); err != nil || len(projected) != 1 || projected["public"] != "yes" {
		t.Fatal(projected, err)
	}
	if _, err := db.Collection("public_v1").InsertOne(ctx, bson.M{"public": "no"}); err == nil {
		t.Fatal("write through read export")
	}
	if err := Ensure(ctx, db, "public_v1", "other", "public"); err == nil {
		t.Fatal("accepted different source")
	}
	if err := Ensure(ctx, db, "public_v1", source.Name(), "public", "private"); err == nil {
		t.Fatal("accepted different fields")
	}
	if err := Ensure(ctx, db, source.Name(), "other", "public"); err == nil {
		t.Fatal("accepted collection as an export")
	}
	for _, fields := range [][]string{nil, {"secret.nested"}, {"$operator"}, {"duplicate", "duplicate"}} {
		if err := Ensure(ctx, db, "invalid", source.Name(), fields...); err == nil {
			t.Fatal("accepted invalid fields")
		}
	}
}
