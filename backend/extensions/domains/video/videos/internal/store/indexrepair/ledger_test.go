package indexrepair

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func due(t *testing.T, st datastore.Store, id int64) {
	t.Helper()
	// Change only the disposable fixture's deadline; this exercises
	// the same CAS selector as an elapsed lease without wall-clock sleeps.
	r, err := st.Collection(WorkCollection).UpdateOne(
		t.Context(),
		datastore.Eq("_id", id),
		datastore.NewMutation().Set("dueAt", time.Unix(1, 0).UTC()),
		false,
	)
	if err != nil || r.Matched != 1 {
		t.Fatal("fixture deadline update failed", err)
	}
}

func TestIntentSurvivesRolledBackVideoTransactionInDifferentMajoritySession(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	store := New(ds, Defaults())
	if err := store.PrepareStorage(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Fence(ctx, 42); !errors.Is(err, errFence) {
		t.Fatal("untransactional fence accepted")
	}
	rollback := errors.New("fixture rollback")
	if ds.ActiveDriver() == "sqlite" {
		gen, err := store.Intent(ctx, 42)
		if err != nil || gen != 1 {
			t.Fatal(gen, err)
		}
		err = ds.WithinTx(ctx, func(tx context.Context) error {
			if err := store.Fence(tx, 42); err != nil {
				return err
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatal(err)
		}
	} else {
		err := ds.WithinTx(ctx, func(tx context.Context) error {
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
	}
	if n, err := ds.Collection(fenceCollection).Count(ctx, datastore.All()); err != nil || n != 0 {
		t.Fatal("uncommitted fence remained", n, err)
	}
	stats, err := store.Stats(ctx)
	if err != nil || stats.Waiting != 1 || stats.OldestWaiting.IsZero() {
		t.Fatal(stats, err)
	}
	if _, ok, err := store.Claim(ctx); err != nil || ok {
		t.Fatal("active sync grace ignored", err)
	}
}
