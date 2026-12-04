package acceptance_test

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store/mongo"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type queryMeter struct {
	telemetry.Observer
	samples []telemetry.Sample
}

func (m *queryMeter) Record(_ context.Context, s telemetry.Sample) { m.samples = append(m.samples, s) }

func TestTagSearchDeadlineIsInstanceLocalAndDoesNotChangeOtherReads(t *testing.T) {
	var hold atomic.Bool
	monitor := &event.CommandMonitor{Succeeded: func(ctx context.Context, ev *event.CommandSucceededEvent) {
		if ev.CommandName == "find" && hold.Load() {
			// On a coarse host clock, a real empty query can finish in the
			// same tick as a 1 ns deadline. Hold only the selected response
			// until its actual budget expires, irrespective of that resolution.
			if _, ok := ctx.Deadline(); ok {
				<-ctx.Done()
			}
		}
	}}
	_, db := mongotest.MongoDatabaseWithMonitor(t, 0, monitor)
	m := new(queryMeter)
	store := catalog.Repository{Raw: persistence.Store{DB: mongoadapters.ForDatabase(db)}, Observer: m}
	ctx := context.Background()
	rows, err := store.Search(ctx, "short")
	if err != nil || rows == nil || len(rows) != 0 || len(m.samples) != 1 || m.samples[0].Outcome != "unknown" {
		t.Fatal("unbudgeted", err, m.samples)
	}
	store.SearchTimeout = time.Nanosecond
	hold.Store(true)
	if _, err = store.Search(ctx, "short"); !errors.Is(err, context.DeadlineExceeded) || m.samples[1].Outcome != "over" {
		t.Fatal("deadline", err, m.samples)
	}
	hold.Store(false)
	rows, err = store.ByIDs(ctx, []float64{1})
	if err != nil || rows == nil || len(m.samples) != 2 {
		t.Fatal("unrelated read", err, m.samples)
	}
	store.SearchTimeout = time.Minute
	rows, err = store.Search(ctx, "short")
	if err != nil || rows == nil || len(m.samples) != 3 || m.samples[2].Outcome != "within" {
		t.Fatal("recovery", err, m.samples)
	}
}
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
	var store catalog.Store = catalog.Repository{Raw: persistence.Store{DB: mongoadapters.ForDatabase(db)}}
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

// The pinned driver omits maxTimeMS from Find commands returning a user-managed
// cursor. This test inspects only the presence of that one command field.
func TestSearchCursorDeadlineDoesNotClaimAServerTimeLimit(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, 30*time.Second)
	var finds, hasLimit atomic.Int32
	mon := &event.CommandMonitor{Started: func(_ context.Context, ev *event.CommandStartedEvent) {
		if ev.CommandName == "find" {
			finds.Add(1)
			if _, err := ev.Command.LookupErr("maxTimeMS"); err == nil {
				hasLimit.Add(1)
			}
		}
	}}
	client, err := mongo.Connect(options.Client().ApplyURI(os.Getenv("DOKIDOKI_TEST_MONGODB_URI")).SetMonitor(mon))
	if err != nil {
		t.Fatal("cannot open monitored fixture client")
	}
	defer client.Disconnect(ctx)
	store := catalog.Repository{Raw: persistence.Store{DB: mongoadapters.ForDatabase(client.Database(db.Name()))}, SearchTimeout: 10 * time.Second}
	if _, err = store.Search(ctx, "simple"); err != nil || finds.Load() != 1 || hasLimit.Load() != 0 {
		t.Fatal("unexpected cursor deadline contract", err, finds.Load(), hasLimit.Load())
	}
}
