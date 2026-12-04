package store

import (
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"testing"
	"time"
)

func TestExistingWatchDateIndex(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 60*time.Second)
	c := db.Collection("video-watch-records")
	keys := bson.D{{Key: "UUID", Value: 1}, {Key: "videoId", Value: 1}, {Key: "watchDate", Value: 1}}
	if _, err := c.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: keys, Options: options.Index().SetName("existing_watch_day").SetUnique(true)}); err != nil {
		t.Fatal(err)
	}
	if err := EnsureLookup(mongoadapters.Adapters())(ctx, db); err != nil {
		t.Fatal(err)
	}
	source := mongoadapters.ForDatabase(db)
	reader := NewWriter(dbconn.New(source.Database))
	today := time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)
	for _, moment := range []time.Time{today, today.Add(time.Hour)} {
		if err := reader.RecordWatch(ctx, "viewer", 3, 10, moment); err != nil {
			t.Fatal(err)
		}
	}
	if err := reader.RecordWatch(ctx, "viewer", 3, 10, today.AddDate(0, 0, 1)); !mongo.IsDuplicateKeyError(err) {
		t.Fatal("existing watchDate constraint changed", err)
	}
	n, err := c.CountDocuments(ctx, bson.M{"watchDateTime": today.UnixMilli(), "watchDate": bson.M{"$exists": false}})
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
}
