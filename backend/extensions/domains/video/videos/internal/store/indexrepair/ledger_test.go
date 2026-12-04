package indexrepair

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/event"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func due(t *testing.T, db *mongo.Database, id int64) {
	t.Helper()
	// Change only the disposable fixture's server-side deadline; this exercises
	// the same CAS selector as an elapsed lease without wall-clock sleeps.
	r, err := db.Collection(WorkCollection).UpdateOne(t.Context(), bson.M{"_id": id}, bson.M{"$set": bson.M{"dueAt": time.Unix(1, 0)}})
	if err != nil || r.MatchedCount != 1 {
		t.Fatal("fixture deadline update failed", err)
	}
}

func TestIntentSurvivesRolledBackVideoTransactionInDifferentMajoritySession(t *testing.T) {
	var primarySession, intentSession bson.Raw
	var majority, transactional bool
	monitor := &event.CommandMonitor{Started: func(_ context.Context, e *event.CommandStartedEvent) {
		if e.CommandName == "update" && e.Command.Lookup("update").StringValue() == fenceCollection {
			primarySession = append(bson.Raw{}, e.Command.Lookup("lsid").Document()...)
		}
		if e.CommandName == "findAndModify" && e.Command.Lookup("findAndModify").StringValue() == WorkCollection {
			intentSession = append(bson.Raw{}, e.Command.Lookup("lsid").Document()...)
			v, _ := e.Command.Lookup("writeConcern", "w").StringValueOK()
			majority = v == "majority"
			_, transactional = e.Command.Lookup("autocommit").BooleanOK()
		}
	}}
	ctx, db := mongotest.MongoDatabaseWithMonitor(t, 30*time.Second, monitor)
	src := mongoadapters.ForDatabase(db)
	store := New(src.Connection(), Defaults())
	if err := store.PrepareStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Fence(ctx, 42); !errors.Is(err, errFence) {
		t.Fatal("untransactional fence accepted")
	}
	rollback := errors.New("fixture rollback")
	err := src.Within(ctx, func(tx context.Context) error {
		if err := store.Fence(tx, 42); err != nil {
			return err
		}
		gen, err := store.Intent(tx, 42)
		if err != nil {
			return err
		}
		if gen != 1 {
			t.Fatal("unexpected generation")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if len(primarySession) == 0 || len(intentSession) == 0 || string(primarySession) == string(intentSession) || !majority || transactional {
		t.Fatal("intent did not use independent majority acknowledgment")
	}
	if n, err := db.Collection(fenceCollection).CountDocuments(ctx, bson.M{}); err != nil || n != 0 {
		t.Fatal("uncommitted fence remained")
	}
	stats, err := store.Stats(ctx)
	if err != nil || stats.Waiting != 1 || stats.OldestWaiting.IsZero() {
		t.Fatal(stats, err)
	}
	if _, ok, err := store.Claim(ctx); err != nil || ok {
		t.Fatal("active sync grace ignored", err)
	}
}
