package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"testing"
)

type joinedSession struct{ DB Database }

func (j joinedSession) RequireJoined(ctx context.Context) error {
	session := mongo.SessionFromContext(ctx)
	if session == nil || !session.TransactionRunning() {
		return transaction.ErrNotJoined
	}
	if session.Client() != j.DB.Database().Client() {
		return transaction.ErrForeignOwner
	}
	return nil
}

func TestCounterAndFolderRollbackTogether(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	d := mongoadapters.ForDatabase(db)
	s := Store{Database: d, Docs: d, Tx: d, Boundary: joinedSession{DB: d}}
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
