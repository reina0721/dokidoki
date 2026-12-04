package acceptance_test

import (
	"context"
	"errors"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/store/mongo"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"testing"
	"time"
)

// The public synchronous contract reports each write independently. A failed watch
// leaves the caller free to refresh browsing history through the same recorder.
func TestIndependentWritesAndCancellation(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 0)
	d := mongoadapters.ForDatabase(db)
	rec := store.Writer{Database: d, Docs: d, Boundary: mongotest.SessionView{Database: db}}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	now := time.Now()
	if err := rec.RecordWatch(cancelled, "viewer", 3, 99, now); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := rec.RecordHistory(ctx, "viewer", 3, 99, now); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Collection("video-watch-records").CountDocuments(ctx, bson.M{}); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	if n, err := db.Collection("browsing-histories").CountDocuments(ctx, bson.M{"UUID": "viewer", "category": "video", "id": "99", "anchor": bson.M{"$exists": false}, "lastUpdateDateTime": now.UnixMilli()}); n != 1 || err != nil {
		t.Fatal(n, err)
	}
}
