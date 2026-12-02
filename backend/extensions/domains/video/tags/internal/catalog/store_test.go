package catalog_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/persistence"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestFindProjectsOldEmbeddedNamesAndEmptyResults(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	id := bson.NewObjectID()
	nameID := bson.NewObjectID()
	raw := bson.M{"_id": id, "tagId": 47, "editDateTime": 123,
		"tagNameList": bson.A{bson.M{"lang": "en", "tagName": bson.A{bson.M{
			"_id": nameID, "name": "Alpha", "isDefault": false,
		}}}}}
	if _, err := db.Collection("video-tags").InsertOne(ctx, raw); err != nil {
		t.Fatal(err)
	}
	var store catalog.Store = persistence.Store{DB: mongoadapters.ForDatabase(db)}
	rows, err := store.Search(ctx, "^aLP")
	if err != nil || len(rows) != 1 {
		t.Fatalf("search %+v, %v", rows, err)
	}
	got := rows[0]
	if got.ID != id.Hex() || got.EditDateTime != 0 || len(got.TagNameList) != 1 || len(got.TagNameList[0].TagName) != 1 {
		t.Fatalf("projected tag %+v", got)
	}
	name := got.TagNameList[0].TagName[0]
	if name.ID != nameID.Hex() || name.IsDefault == nil || *name.IsDefault || name.IsOriginalTagName != nil {
		t.Fatalf("legacy name %+v", name)
	}
	for _, ids := range [][]float64{{47, 99}, {99}} {
		found, err := store.ByIDs(ctx, ids)
		if err != nil || found == nil || len(found) != len(ids)-1 {
			t.Fatalf("get %v: %+v, %v", ids, found, err)
		}
	}
}
