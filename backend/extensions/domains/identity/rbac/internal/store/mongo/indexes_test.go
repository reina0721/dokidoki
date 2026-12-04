package store

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"testing"
)

func TestRBACIndexConflictIsNonDestructive(t *testing.T) {
	ctx, db := rbacTestDB(t)
	_, err := db.Collection(rbacPaths).Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "apiPath", Value: 1}}, Options: options.Index().SetName("non_unique")})
	if err != nil {
		t.Fatal(err)
	}
	if err = EnsureRBACIndexes(ctx, db, mongoadapters.Adapters()); err == nil {
		t.Fatal("accepted incompatible index")
	}
	// Incompatibility must not silently replace the non-unique index.
	for range 2 {
		if _, err = db.Collection(rbacPaths).InsertOne(ctx, bson.M{"apiPath": "/same"}); err != nil {
			t.Fatal(err)
		}
	}
}
