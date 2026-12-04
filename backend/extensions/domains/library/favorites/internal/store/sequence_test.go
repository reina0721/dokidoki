package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

func TestCounterAndFolderRollbackTogether(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	d := mongoadapters.ForDatabase(db)
	s := New(dbconn.New(d.Database), d)
	if err := EnsureIndex(d)(ctx, db); err != nil {
		t.Fatal(err)
	}
	id := bson.NewObjectID()
	if _, err := db.Collection("favorites").InsertOne(ctx, bson.M{"_id": id, "favoritesId": 22}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFavorites(ctx, bson.M{"_id": id, "creator": 7}); !mongo.IsDuplicateKeyError(err) {
		t.Fatal(err)
	}
	if err := db.Collection("sequence-values").FindOne(ctx, bson.M{"_id": "favorites"}).Err(); err != mongo.ErrNoDocuments {
		t.Fatal(err)
	}
	result, err := s.CreateFavorites(ctx, bson.M{"_id": bson.NewObjectID(), "creator": 7})
	if err != nil || result["favoritesId"] != int64(23) {
		t.Fatal(result, err)
	}
	result, err = s.CreateFavorites(ctx, bson.M{"_id": bson.NewObjectID(), "creator": 7})
	if err != nil || result["favoritesId"] != int64(24) {
		t.Fatal("embedded binding lost stored sequence", result, err)
	}
}
