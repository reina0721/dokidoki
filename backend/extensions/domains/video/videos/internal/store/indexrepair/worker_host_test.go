package indexrepair_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store/indexrepair"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type index struct {
	mu        sync.Mutex
	fail      bool
	published map[int64]bool
}

func (s *index) Enabled() bool { return true }
func (s *index) change(id int64, publish bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errors.New("upstream unavailable")
	}
	s.published[id] = publish
	return nil
}
func (s *index) Publish(_ context.Context, p persistence.SearchProjection) error {
	return s.change(p.VideoID, true)
}
func (s *index) Delete(_ context.Context, id int64) error { return s.change(id, false) }

func waitStats(t *testing.T, ctx context.Context, l *indexrepair.Ledger, want func(indexrepair.Stats) bool) {
	t.Helper()
	timer := time.NewTicker(10 * time.Millisecond)
	defer timer.Stop()
	for {
		stats, err := l.Stats(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if want(stats) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(stats, ctx.Err())
		case <-timer.C:
		}
	}
}

func TestRealHostRetriesToManualAndReplayClearsBacklog(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Settings{Lease: 2 * time.Second, Backoff: 10 * time.Millisecond, MaxBackoff: 20 * time.Millisecond, MaxAttempts: 2})
	if err := ds.Collection("videos").InsertMany(ctx, []any{
		datastore.Document{"videoId": int64(1), "pendingReview": false},
		datastore.Document{"videoId": int64(2), "pendingReview": true},
	}, true); err != nil {
		t.Fatal(err)
	}
	remote := &index{fail: true, published: map[int64]bool{2: true, 3: true}}
	svc := &persistence.VideoStore{Store: ds, Index: remote}
	u, err := indexworker.Unit(indexworker.Settings{Poll: 10 * time.Millisecond, AttemptTimeout: time.Second, InventoryInterval: time.Hour}, l, svc, indexrepair.Inventory{Store: ds, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{1, 2, 3} {
		if err := l.Enroll(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Manual == 3 && s.Running+s.Waiting == 0 })
	n, err := ds.Collection(indexrepair.WorkCollection).Count(ctx, datastore.And(datastore.Eq("reason", "upstream"), datastore.Eq("attempts", 2)))
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	remote.mu.Lock()
	remote.fail = false
	remote.mu.Unlock()
	var out bytes.Buffer
	runOps := func(s indexworker.OpsSettings) report {
		t.Helper()
		out.Reset()
		ops, err := indexworker.Ops(s, l, indexrepair.Inventory{Store: ds, Work: l}, &out)
		if err != nil {
			t.Fatal(err)
		}
		if err = ops.Start(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}
		var r report
		if err = json.Unmarshal(out.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	manual := runOps(indexworker.OpsSettings{Action: "manual"})
	if manual.Manual == nil || len(manual.Manual.Items) != 3 {
		t.Fatal(manual)
	}
	for _, item := range manual.Manual.Items {
		if item.Reason != "upstream" || item.Attempts != 2 {
			t.Fatal(item)
		}
		r := runOps(indexworker.OpsSettings{Action: "replay", ID: item.ID})
		if r.Replayed == nil || !*r.Replayed {
			t.Fatal(r)
		}
	}
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Clean == 3 && s.Manual+s.Running+s.Waiting == 0 })
	remote.mu.Lock()
	defer remote.mu.Unlock()
	if !remote.published[1] || remote.published[2] || remote.published[3] {
		t.Fatal(remote.published)
	}
}

func TestPeriodicInventoryRepairsUnregisteredAndLateEffects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Settings{Lease: 2 * time.Second})
	if err := ds.Collection("removed-videos").InsertOne(ctx, datastore.Document{"videoId": int64(71)}); err != nil {
		t.Fatal(err)
	}
	remote := &index{published: map[int64]bool{71: true}}
	svc := &persistence.VideoStore{Store: ds, Index: remote}
	u, err := indexworker.Unit(indexworker.Settings{Poll: time.Millisecond * 5, AttemptTimeout: time.Second, InventoryInterval: time.Millisecond * 25}, l, svc, indexrepair.Inventory{Store: ds, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	waitMissing := func() {
		t.Helper()
		for {
			remote.mu.Lock()
			published := remote.published[71]
			remote.mu.Unlock()
			if !published {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("archived video visible", ctx.Err())
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	waitMissing()
	waitStats(t, ctx, l, func(s indexrepair.Stats) bool { return s.Clean == 1 })
	if _, err := ds.Collection("removed-videos").DeleteOne(ctx, datastore.Eq("videoId", int64(71))); err != nil {
		t.Fatal(err)
	}
	remote.mu.Lock()
	remote.published[71] = true
	remote.mu.Unlock()
	waitMissing() // only the clean tombstone remains to correct a delayed remote write
}

type controlledRestore func(context.Context, int64, func(context.Context) error) error

func (f controlledRestore) RestoreIndex(ctx context.Context, id int64, fn func(context.Context) error) error {
	return f(ctx, id, fn)
}

func TestStaleExternalCompletionRechecksNewGeneration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Settings{Hold: time.Millisecond, Lease: time.Second})
	if err := l.Prepare(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.Enroll(ctx, 11); err != nil {
		t.Fatal(err)
	}
	c, ok, err := l.Claim(ctx)
	if !ok || err != nil {
		t.Fatal(ok, err)
	}
	var next int64
	r := controlledRestore(func(call context.Context, id int64, fence func(context.Context) error) error {
		if err := ds.WithinTx(call, fence); err != nil {
			return err
		}
		// Simulate an old completion arriving after a newer synchronous writer
		// already reconciled and acknowledged the same identity.
		var err error
		next, err = l.Intent(ctx, id)
		if err != nil {
			return err
		}
		ok, err := l.Confirm(ctx, id, next)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		return nil
	})

	if err := indexworker.RunClaim(ctx, 500*time.Millisecond, l, r, c); err != nil {
		t.Fatal(err)
	}
	var doc datastore.Document
	if err := ds.Collection(indexrepair.WorkCollection).FindOne(
		ctx,
		datastore.And(datastore.Eq("_id", int64(11)), datastore.Eq("state", "waiting"), datastore.Eq("generation", next+1)),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		t.Fatal(err)
	}
	r = controlledRestore(func(ctx context.Context, _ int64, fence func(context.Context) error) error {
		err := ds.WithinTx(ctx, fence)
		if !errors.Is(err, indexworker.ErrClaimLost) {
			t.Fatal(err)
		}
		return err
	})
	if err := indexworker.RunClaim(ctx, 500*time.Millisecond, l, r, c); err != nil {
		t.Fatal(err)
	}
	if err := ds.Collection(indexrepair.WorkCollection).FindOne(
		ctx,
		datastore.And(datastore.Eq("_id", int64(11)), datastore.Eq("generation", next+1)),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		t.Fatal(err)
	}
}

func TestQuiesceCancelsInFlightAndLeavesClaimForTakeover(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ds := datastoretest.NewStore(t, "domains.videos")
	l := indexrepair.New(ds, indexrepair.Settings{Lease: 150 * time.Millisecond})
	if err := l.Enroll(ctx, 17); err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	r := controlledRestore(func(call context.Context, _ int64, _ func(context.Context) error) error {
		close(entered)
		<-call.Done()
		<-release
		return call.Err()
	})
	u, err := indexworker.Unit(indexworker.Settings{Poll: time.Millisecond, AttemptTimeout: 100 * time.Millisecond, InventoryInterval: time.Hour}, l, r, indexrepair.Inventory{Store: ds, Work: l}, nil)
	if err != nil {
		t.Fatal(err)
	}
	app, err := host.New(host.Plan{Units: []host.Unit{u}}, host.Options{ShutdownTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	deadline, cancelQ := context.WithTimeout(ctx, 10*time.Millisecond)
	err = u.Quiesce(deadline)
	cancelQ()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	close(release)
	if err := app.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	var doc datastore.Document
	if err := ds.Collection(indexrepair.WorkCollection).FindOne(
		ctx,
		datastore.And(datastore.Eq("_id", int64(17)), datastore.Eq("state", "running"), datastore.Eq("attempts", 1)),
		datastore.FindOneOptions{},
		&doc,
	); err != nil {
		t.Fatal(err)
	}
	for {
		c, ok, err := l.Claim(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			if c.ID != 17 || c.Attempts != 2 {
				t.Fatal(c)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

type report struct {
	Replayed *bool
	Manual   *struct {
		Items []struct {
			ID       int64
			Attempts int
			Reason   string
		}
		NextAfter int64
	}
	Status *struct{ Inventory struct{ Revision int64 } }
}
