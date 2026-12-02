package store

import (
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

func TestWatchAndHistoryKeysAcrossBindings(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys StableKeys
	}{{"embedded", nil}, {"selected", mongoadapters.Adapters()}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, db := mongotest.MongoDatabase(t, 0)
			source := mongoadapters.ForDatabase(db)
			w := Writer{Database: source, Docs: source, Keys: tc.keys}
			day := time.UnixMilli(1781481600000).UTC()
			for _, now := range []time.Time{day.Add(time.Hour), day.Add(2 * time.Hour)} {
				if err := w.RecordWatch(ctx, "viewer", 3, 10, now); err != nil {
					t.Fatal(err)
				}
				if err := w.RecordHistory(ctx, "viewer", 3, 10, now); err != nil {
					t.Fatal(err)
				}
			}
			for _, v := range []struct{ collection, id string }{{"browsing-histories", "9ea6a2b64768396dde7cfcda"}, {"video-watch-records", "8758166f312faca6efb6e5fd"}} {
				var row struct {
					ID bson.ObjectID `bson:"_id"`
				}
				if err := db.Collection(v.collection).FindOne(ctx, bson.M{}).Decode(&row); err != nil || row.ID.Hex() != v.id {
					t.Fatal(v.collection, err, row.ID.Hex())
				}
				if count, err := db.Collection(v.collection).CountDocuments(ctx, bson.M{}); err != nil || count != 1 {
					t.Fatal(v.collection, count, err)
				}
			}
			old := bson.NewObjectID()
			if _, err := db.Collection("browsing-histories").InsertOne(ctx, bson.M{"_id": old, "UUID": "viewer", "uid": int64(3), "category": "video", "id": "11"}); err != nil {
				t.Fatal(err)
			}
			if err := w.RecordHistory(ctx, "viewer", 3, 11, day); err != nil {
				t.Fatal(err)
			}
			if err := db.Collection("browsing-histories").FindOne(ctx, bson.M{"_id": old, "lastUpdateDateTime": day.UnixMilli()}).Err(); err != nil {
				t.Fatal("historical ID not updated in place", err)
			}
		})
	}
}

func TestConcurrentHistoryMergeAcrossBindingsUpdatesOneRecord(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	src := mongoadapters.ForDatabase(db)
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, keys := range []StableKeys{nil, src} {
		writer := Writer{Keys: keys, Database: src, Docs: src}
		go func() {
			<-start
			_, err := writer.MergeBrowsingHistory(ctx, "viewer", 3, "video", "10", nil, 100)
			done <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	id, err := bson.ObjectIDFromHex("9ea6a2b64768396dde7cfcda")
	if err != nil {
		t.Fatal(err)
	}
	collection := db.Collection("browsing-histories")
	if err := collection.FindOne(ctx, bson.M{"_id": id, "lastUpdateDateTime": int64(100)}).Err(); err != nil {
		t.Fatal(err)
	}
	if n, err := collection.CountDocuments(ctx, bson.M{}); n != 1 || err != nil {
		t.Fatal("duplicate history", n, err)
	}
}
