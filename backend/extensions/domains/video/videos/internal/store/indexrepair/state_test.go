package indexrepair_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

func due(t *testing.T, st datastore.Store, id int64) {
	t.Helper()
	// Change only the disposable fixture's deadline; this exercises
	// the same CAS selector as an elapsed lease without wall-clock sleeps.
	r, err := st.Collection(indexrepair.WorkCollection).UpdateOne(
		t.Context(),
		datastore.Eq("_id", id),
		datastore.NewMutation().Set("dueAt", time.Unix(1, 0).UTC()),
		false,
	)
	if err != nil || r.Matched != 1 {
		t.Fatal("fixture deadline update failed", err)
	}
}

func TestTwoClientsGenerationLeaseTakeoverManualReplayAndLateRecheck(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	cfg := indexrepair.Defaults()
	cfg.MaxAttempts = 2
	a := indexrepair.New(ds, cfg)
	b := indexrepair.New(ds, cfg)
	if err := a.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if err := b.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	const id = int64(17)
	first, err := a.Intent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	next, err := b.Intent(ctx, id)
	if err != nil || next != first+1 {
		t.Fatal("generation reused", err)
	}
	if ok, err := a.Confirm(ctx, id, first); err != nil || ok {
		t.Fatal("old sync cleared a new intent", err)
	}
	if err = b.Recheck(ctx, id); err != nil {
		t.Fatal(err)
	}
	if ok, err := b.Confirm(ctx, id, next); err != nil || ok {
		t.Fatal("a stale external effect was erased by sync confirmation", err)
	}
	due(t, ds, id)
	var wg sync.WaitGroup
	claims := make(chan indexstate.Claim, 2)
	start := make(chan struct{})
	for _, owner := range []*indexrepair.Ledger{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			c, ok, err := owner.Claim(ctx)
			if err != nil {
				t.Error(err)
			}
			if ok {
				claims <- c
			}
		}()
	}
	close(start)
	wg.Wait()
	close(claims)
	if len(claims) != 1 {
		t.Fatal("expected exactly one owner")
	}
	old := <-claims
	if ok, err := a.Owns(ctx, old); err != nil || !ok {
		t.Fatal("claim absent", err)
	}
	due(t, ds, id)
	if ok, err := b.Finish(ctx, old); err != nil || ok {
		t.Fatal("expired claim acknowledged before takeover", err)
	}
	lease, ok, err := b.Claim(ctx)
	if err != nil || !ok || lease.Generation != next || lease.Token == old.Token || lease.Attempts != 2 {
		t.Fatal("invalid takeover", err)
	}
	if ok, err := a.Fail(ctx, old, "upstream"); err != nil || ok {
		t.Fatal("old owner failed the new lease")
	}
	if ok, err := b.Fail(ctx, lease, "synthetic-private-error"); err != nil || !ok {
		t.Fatal("current failure rejected", err)
	}
	var stored struct {
		State  string `store:"state"`
		Reason string `store:"reason"`
	}
	if err := ds.Collection(indexrepair.WorkCollection).FindOne(ctx, datastore.Eq("_id", id), datastore.FindOneOptions{}, &stored); err != nil || stored.State != "manual" || stored.Reason != "unknown" {
		t.Fatal("unbounded reason or missing manual state", stored, err)
	}
	for _, f := range []func(context.Context, int64) error{a.Enroll, b.Recheck} {
		if err := f(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := a.Stats(ctx); err != nil || st.Manual != 1 || st.Waiting != 0 {
		t.Fatal(st, err)
	}
	if ok, err := b.Replay(ctx, id); err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := a.Replay(ctx, id); err != nil || ok {
		t.Fatal("duplicate replay accepted")
	}
	fresh, ok, err := a.Claim(ctx)
	if err != nil || !ok || fresh.Generation <= next || fresh.Attempts != 1 {
		t.Fatal("replay did not create a fresh budget", err)
	}
	if ok, err := a.Finish(ctx, fresh); err != nil || !ok {
		t.Fatal(err)
	}
	if err := b.Recheck(ctx, id); err != nil {
		t.Fatal(err)
	} // Late previous remote response after latest completion.
	if ok, err := a.Finish(ctx, fresh); err != nil || ok {
		t.Fatal("late owner deleted replacement")
	}
	due(t, ds, id)
	last, ok, err := a.Claim(ctx)
	if err != nil || !ok {
		t.Fatal(err)
	}
	if ok, err := a.Finish(ctx, last); err != nil || !ok {
		t.Fatal(err)
	}
	if st, err := b.Stats(ctx); err != nil || st.Clean != 1 || st.Waiting+st.Manual+st.Running != 0 {
		t.Fatal(st, err)
	}
	if err := a.Enroll(ctx, id); err != nil {
		t.Fatal(err)
	}
	enrolled, ok, err := b.Claim(ctx)
	if err != nil || !ok || enrolled.Generation <= last.Generation {
		t.Fatal("inventory could not revisit clean tombstone", err)
	}
}
