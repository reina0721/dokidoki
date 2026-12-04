package history

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestHistoryProjectionIncludesPendingCardsAndOnlyDeclaredFields(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	if _, err := db.Collection("videos").InsertMany(ctx, []bson.M{{"videoId": 9, "uploaderId": 7, "title": "draft", "pendingReview": true, "unrelated": "sensitive"}, {"videoId": 10, "pendingReview": false}}); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(ctx, db, mongoadapters.ForDatabase(db)); err != nil {
		t.Fatal(err)
	}
	coll := db.Collection((Source{}).HistoryVideoSourceV1())
	var row bson.M
	if err := coll.FindOne(ctx, bson.M{"videoId": 9}).Decode(&row); err != nil || len(row) != 3 || row["title"] != "draft" || row["_id"] != nil || row["pendingReview"] != nil || row["unrelated"] != nil {
		t.Fatal(row, err)
	}
	if n, err := coll.CountDocuments(ctx, bson.M{}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
