package watch

import (
	"context"
	"errors"
	"hash/maphash"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type testStore struct {
	Entered         chan Observation
	Release         chan struct{}
	Writes          atomic.Int32
	SharedWrites    atomic.Int32
	IndependentOnly bool
	Duplicate       bool
}

func (s *testStore) Independent(context.Context) bool { return s.IndependentOnly }
func (s *testStore) Write(ctx context.Context, o Observation) error {
	s.Writes.Add(1)
	return ctx.Err()
}
func (s *testStore) Shared(ctx context.Context, o Observation, seal func() bool) (bool, error) {
	s.SharedWrites.Add(1)
	s.Entered <- o
	select {
	case <-s.Release:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	joined := seal()
	return !s.Duplicate || !joined, nil
}
func started(t *testing.T, s *testStore) (*Buffer, *host.App) {
	t.Helper()
	b := New(s, nil)
	app, err := host.New(host.Plan{Units: []host.Unit{b.Unit("watch")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err = app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		if err := app.Stop(ctx); err != nil {
			t.Error(err)
		}
	})
	return b, app
}
func record(ctx context.Context, b *Buffer, o Observation) <-chan error {
	out := make(chan error, 1)
	go func() { out <- b.Record(ctx, o) }()
	return out
}
func until(t *testing.T, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !f() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the observed queue state")
		}
		runtime.Gosched()
	}
}
func lane(b *Buffer, o Observation) *shard {
	k, _ := day(o)
	return b.lanes[maphash.Comparable(b.seed, k)%shards]
}
func sameLane(b *Buffer, o Observation, video int64) Observation {
	target := lane(b, o)
	for o.Video = video; lane(b, o) != target; o.Video++ {
	}
	return o
}
func TestOverlappingWatchWaitsForDurabilityAndKeepsFirstObservation(t *testing.T) {
	s := &testStore{Entered: make(chan Observation, 1), Release: make(chan struct{})}
	b, _ := started(t, s)
	o := Observation{UUID: "viewer", UID: 11, Video: 13, At: time.Date(2025, 7, 1, 10, 0, 0, 0, time.UTC)}
	leader := record(t.Context(), b, o)
	if first := <-s.Entered; first != o {
		t.Fatal("first observation", first)
	}
	c, cancel := context.WithCancel(t.Context())
	follower := o
	follower.At = o.At.Add(time.Hour)
	abandoned := record(c, b, follower)
	survivor := record(t.Context(), b, follower)
	sh := lane(b, o)
	until(t, func() bool { sh.mu.Lock(); defer sh.mu.Unlock(); return sh.users == 3 })
	cancel()
	if !errors.Is(<-abandoned, context.Canceled) {
		t.Fatal("cancelled follower acknowledged")
	}
	select {
	case <-survivor:
		t.Fatal("acknowledged before commit")
	default:
	}
	close(s.Release)
	for _, ack := range []<-chan error{leader, survivor} {
		if err := <-ack; err != nil {
			t.Fatal(err)
		}
	}
	if s.SharedWrites.Load() != 1 || s.Writes.Load() != 0 {
		t.Fatal("duplicate writes", s.SharedWrites.Load(), s.Writes.Load())
	}
}
func TestBoundedShardCancellationAndDrain(t *testing.T) {
	s := &testStore{Entered: make(chan Observation, 2), Release: make(chan struct{})}
	b, app := started(t, s)
	o := Observation{UUID: "viewer", UID: 1, Video: 1, At: time.Unix(1700000000, 0)}
	sh := lane(b, o)
	contexts, cancel := context.WithCancel(t.Context())
	leading := record(t.Context(), b, o)
	<-s.Entered
	var waiting []<-chan error
	for i := 1; i < callersPerShard+waitingPerShard; i++ {
		waiting = append(waiting, record(contexts, b, o))
	}
	until(t, func() bool {
		sh.mu.Lock()
		defer sh.mu.Unlock()
		return sh.users == callersPerShard && sh.waiting == waitingPerShard
	})
	if err := b.Record(t.Context(), o); !errors.Is(err, ErrFull) {
		t.Fatal("full lane admitted work", err)
	}
	cancel()
	for _, w := range waiting {
		if !errors.Is(<-w, context.Canceled) {
			t.Fatal("overflow failed to cancel")
		}
	}
	single, stop := context.WithCancel(t.Context())
	skipped := record(single, b, sameLane(b, o, 3))
	until(t, func() bool { sh.mu.Lock(); defer sh.mu.Unlock(); return len(sh.queue) == 1 })
	stop()
	if !errors.Is(<-skipped, context.Canceled) {
		t.Fatal("unstarted job acknowledged")
	}
	done := make(chan error, 1)
	go func() { done <- app.Stop(t.Context()) }()
	until(t, func() bool { sh.mu.Lock(); defer sh.mu.Unlock(); return sh.closed })
	if err := b.Record(t.Context(), o); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	select {
	case <-done:
		t.Fatal("stopped before accepted work settled")
	default:
	}
	close(s.Release)
	if err := <-leading; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s.SharedWrites.Load() != 1 {
		t.Fatal("cancelled job reached store", s.SharedWrites.Load())
	}
}
func TestDayWindowAndDuplicateFallback(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		d     time.Time
		hours int64
	}{{time.Date(2025, 3, 9, 12, 0, 0, 0, ny), 23}, {time.Date(2025, 11, 2, 12, 0, 0, 0, ny), 25}} {
		o := Observation{UUID: "actor", UID: 1, Video: 2, At: tc.d}
		k, ok := day(o)
		if !ok || (k.end-k.start) != tc.hours*time.Hour.Milliseconds() {
			t.Fatal("DST interval", k)
		}
		same := o
		same.At = tc.d.UTC()
		utc, _ := day(same)
		if utc == k {
			t.Fatal("distinct local day merged")
		}
		for _, edge := range []int64{k.start, k.end} {
			o.At = time.UnixMilli(edge).In(ny)
			if _, eligible := day(o); eligible {
				t.Fatal("inclusive day edge merged", edge)
			}
		}
	}
	s := &testStore{Entered: make(chan Observation, 1), Release: make(chan struct{}), Duplicate: true}
	b, _ := started(t, s)
	o := Observation{UUID: "actor", UID: 1, Video: 2, At: time.Unix(1700000000, 0).UTC()}
	one := record(t.Context(), b, o)
	<-s.Entered
	two := record(t.Context(), b, o)
	sh := lane(b, o)
	until(t, func() bool { sh.mu.Lock(); defer sh.mu.Unlock(); return sh.users == 2 })
	close(s.Release)
	if err := <-one; err != nil {
		t.Fatal(err)
	}
	if err := <-two; err != nil {
		t.Fatal(err)
	}
	if s.Writes.Load() != 1 {
		t.Fatal("duplicate legacy rows suppressed original individual writes")
	}
}

// Independent keys settle individually, even when they hit the same bounded worker.
type mixedStore struct{ fail int64 }

func (s mixedStore) Independent(context.Context) bool { return false }
func (s mixedStore) Write(ctx context.Context, o Observation) error {
	if o.Video == s.fail {
		return errors.New("individual write rejected")
	}
	return nil
}
func (s mixedStore) Shared(ctx context.Context, o Observation, seal func() bool) (bool, error) {
	seal()
	return true, s.Write(ctx, o)
}
func TestMixedKeysDoNotShareOneSuccessBit(t *testing.T) {
	b := New(mixedStore{fail: 42}, nil)
	app, err := host.New(host.Plan{Units: []host.Unit{b.Unit("watch")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Stop(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	first := Observation{UUID: "actor", UID: 1, Video: 42, At: time.Unix(1700000000, 0)}
	other := sameLane(b, first, 43)
	rejected := record(t.Context(), b, first)
	accepted := record(t.Context(), b, other)
	if err := <-rejected; err == nil {
		t.Fatal("failed item acknowledged")
	}
	if err := <-accepted; err != nil {
		t.Fatalf("unrelated key failed: %v", err)
	}
}

func TestDistinctKeysCannotOverflowPendingBudget(t *testing.T) {
	s := &testStore{Entered: make(chan Observation, 1), Release: make(chan struct{})}
	b, _ := started(t, s)
	o := Observation{UUID: "actor", UID: 1, Video: 1, At: time.Unix(1700000000, 0)}
	sh := lane(b, o)
	leader := record(t.Context(), b, o)
	<-s.Entered
	c, cancel := context.WithCancel(t.Context())
	defer cancel()
	pending := make([]<-chan error, 0, keysPerShard)
	next := o.Video + 1
	for range keysPerShard {
		item := sameLane(b, o, next)
		next = item.Video + 1
		pending = append(pending, record(c, b, item))
	}
	until(t, func() bool {
		sh.mu.Lock()
		defer sh.mu.Unlock()
		return len(sh.flights) == keysPerShard && sh.waiting == 1
	})
	cancel()
	for _, ack := range pending {
		if !errors.Is(<-ack, context.Canceled) {
			t.Fatal("queued job was acknowledged")
		}
	}
	close(s.Release)
	if err := <-leader; err != nil {
		t.Fatal(err)
	}
	if s.SharedWrites.Load() != 1 {
		t.Fatal("abandoned key was sent", s.SharedWrites.Load())
	}
}

func TestDispatchedWatchCannotAcknowledgeBeforeWrite(t *testing.T) {
	s := &testStore{Entered: make(chan Observation, 1), Release: make(chan struct{})}
	b, _ := started(t, s)
	o := Observation{UUID: "actor", UID: 9, Video: 42, At: time.Unix(1700000000, 0)}
	ack := record(t.Context(), b, o)
	<-s.Entered
	select {
	case err := <-ack:
		close(s.Release)
		t.Fatalf("watch acknowledged before persistence completed: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	close(s.Release)
	if err := <-ack; err != nil {
		t.Fatal(err)
	}
}
