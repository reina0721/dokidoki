package api_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFoldersReadRetainsExplicitNullAndExactIdentifier(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	source := mongoadapters.ForDatabase(db)
	var repo api.Repository
	repo, err := favorites.BindRepository(favorites.StoreInputs{Database: dbconn.New(source.Database), Transactions: source})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("favorites").InsertOne(ctx, bson.M{"_id": int64(9007199254740993), "creator": int64(7), "favoritesId": 9, "favoritesCover": nil}); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.Folders(ctx, 7)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	row := rows[0]
	if string(row.ID) != "9007199254740993" || string(row.Cover) != "null" || row.Bio != nil {
		t.Fatalf("projected folder %+v", row)
	}
}
