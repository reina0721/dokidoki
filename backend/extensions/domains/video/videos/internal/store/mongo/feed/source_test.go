package feed_test

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/mongo/feed"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
)

func TestPublicMongoExportRejectsBroaderViewAtItsName(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	owner := mongoadapters.ForDatabase(db)
	_, err := db.Collection("videos").InsertMany(ctx, []bson.M{{"videoId": 1, "pendingReview": true, "title": "draft"}, {"videoId": 2, "pendingReview": false, "title": "live", "private": "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := feed.Ensure(ctx, db, owner); err != nil {
		t.Fatal(err)
	}
	n, err := db.Collection(feed.Name).CountDocuments(ctx, bson.M{})
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	raw, err := db.Collection(feed.Name).FindOne(ctx, bson.M{"videoId": 2}).Raw()
	if err != nil || raw.Lookup("private").Type != 0 || raw.Lookup("pendingReview").Type != 0 || raw.Lookup("_id").Type == 0 {
		t.Fatal(raw, err)
	}
	if err := feed.Ensure(ctx, db, owner); err != nil {
		t.Fatal(err)
	}
	if err := db.Collection(feed.Name).Drop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := owner.EnsureReadProjection(ctx, db, feed.Name, "videos", "videoId", "title"); err != nil {
		t.Fatal(err)
	}
	if err := feed.Ensure(ctx, db, owner); err == nil {
		t.Fatal("accepted a broader export without the review predicate")
	}
}
