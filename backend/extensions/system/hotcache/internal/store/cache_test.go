package store_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/system/hotcache/internal/store"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type fakeObserver struct {
	mu         sync.Mutex
	registered map[string]bool
	outcomes   map[string]int
	evicted    int64
}

func newFakeObserver() *fakeObserver {
	return &fakeObserver{registered: map[string]bool{}, outcomes: map[string]int{}}
}

func (o *fakeObserver) Start(ctx context.Context, _ string) (context.Context, func(error)) {
	return ctx, func(error) {}
}
func (o *fakeObserver) Record(_ context.Context, s telemetry.Sample) {
	if s.Signal != "read.cache" {
		return
	}
	o.mu.Lock()
	o.outcomes[s.Outcome]++
	o.mu.Unlock()
}
func (o *fakeObserver) Active(context.Context, string, int64)           {}
func (o *fakeObserver) Extract(ctx context.Context, _, _ string) context.Context { return ctx }
func (o *fakeObserver) Inject(context.Context, string) string           { return "" }
func (o *fakeObserver) RegisterReadCache(name string) error {
	o.mu.Lock()
	o.registered[name] = true
	o.mu.Unlock()
	return nil
}
func (o *fakeObserver) Add(_ context.Context, n int64, attrs ...telemetry.Attr) {
	if len(attrs) == 1 && attrs[0].Name == "read_cache_evicted_bytes" {
		o.mu.Lock()
		o.evicted += n
		o.mu.Unlock()
	}
}

func TestSingleflightCoalescesAndSurvivesLeaderCancel(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	obs := newFakeObserver()
	f := store.NewFactory(store.Settings{Enabled: true}, clk, obs)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "videos-detail",
		MaxEntries: 64,
		MaxBytes:   4096,
		DefaultTTL: 30 * time.Second,
		Shards:     4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !obs.registered["videos-detail"] {
		t.Fatal("expected RegisterReadCache to be invoked")
	}

	started := make(chan struct{})
	release := make(chan struct{})
	var loads atomic.Int32
	loader := func(ctx context.Context) (hotcache.Entry, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return hotcache.Entry{Value: "v1", Bytes: 16}, nil
	}

	leaderCtx, cancelLeader := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	var leaderErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, leaderErr = ns.GetOrLoad(leaderCtx, "k1", loader)
	}()
	<-started

	const followers = 20
	results := make([]any, followers)
	errs := make([]error, followers)
	for i := 0; i < followers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = ns.GetOrLoad(context.Background(), "k1", loader)
		}(i)
	}
	// Cancel leader while load is in flight; shared load must still succeed for followers.
	cancelLeader()
	close(release)
	wg.Wait()

	if !errors.Is(leaderErr, context.Canceled) {
		t.Fatalf("leader err = %v, want context.Canceled", leaderErr)
	}
	if got := loads.Load(); got != 1 {
		t.Fatalf("loads = %d, want 1", got)
	}
	for i := 0; i < followers; i++ {
		if errs[i] != nil || results[i] != "v1" {
			t.Fatalf("follower %d got (%v, %v), want (\"v1\", nil)", i, results[i], errs[i])
		}
	}
	// Subsequent read hits L1 cache directly.
	val, err := ns.GetOrLoad(context.Background(), "k1", func(context.Context) (hotcache.Entry, error) {
		t.Fatal("unexpected cache miss")
		return hotcache.Entry{}, nil
	})
	if err != nil || val != "v1" {
		t.Fatalf("cached read got (%v, %v)", val, err)
	}
	// Advance past TTL -> cache expires and reloads.
	clk.Advance(31 * time.Second)
	val, err = ns.GetOrLoad(context.Background(), "k1", func(context.Context) (hotcache.Entry, error) {
		return hotcache.Entry{Value: "v2", Bytes: 16}, nil
	})
	if err != nil || val != "v2" {
		t.Fatalf("post-expiry read got (%v, %v), want (\"v2\", nil)", val, err)
	}
}

func TestDeleteSupersedesInFlightLoad(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	obs := newFakeObserver()
	f := store.NewFactory(store.Settings{Enabled: true}, clk, obs)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "accounts-session",
		MaxEntries: 16,
		MaxBytes:   1024,
		DefaultTTL: 15 * time.Second,
		Shards:     1,
	})
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = ns.GetOrLoad(context.Background(), "tok", func(context.Context) (hotcache.Entry, error) {
			close(started)
			<-release
			return hotcache.Entry{Value: "stale", Bytes: 16}, nil
		})
	}()
	<-started
	ns.Delete("tok")
	close(release)
	<-done

	if _, ok := ns.Get(context.Background(), "tok"); ok {
		t.Fatal("stale superseded entry must NOT be populated in cache")
	}
	obs.mu.Lock()
	superseded := obs.outcomes["superseded"]
	obs.mu.Unlock()
	if superseded != 1 {
		t.Fatalf("superseded count = %d, want 1", superseded)
	}
}

func TestByteAndEntryEvictionAndOversizeBypass(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	obs := newFakeObserver()
	f := store.NewFactory(store.Settings{Enabled: true}, clk, obs)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:          "profiles-card",
		MaxEntries:    2,
		MaxBytes:      100,
		MaxEntryBytes: 60,
		DefaultTTL:    time.Minute,
		Shards:        1,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Oversize entry is returned but not stored.
	v, err := ns.GetOrLoad(context.Background(), "huge", func(context.Context) (hotcache.Entry, error) {
		return hotcache.Entry{Value: "big", Bytes: 80}, nil
	})
	if err != nil || v != "big" {
		t.Fatalf("oversize load got (%v, %v)", v, err)
	}
	if _, ok := ns.Get(context.Background(), "huge"); ok {
		t.Fatal("oversize entry must not be stored")
	}

	ns.Set(context.Background(), "a", hotcache.Entry{Value: 1, Bytes: 50})
	ns.Set(context.Background(), "b", hotcache.Entry{Value: 2, Bytes: 50})
	ns.Set(context.Background(), "c", hotcache.Entry{Value: 3, Bytes: 50}) // evicts "a"
	if _, ok := ns.Get(context.Background(), "a"); ok {
		t.Fatal("expected oldest entry 'a' to be evicted")
	}
	if _, ok := ns.Get(context.Background(), "c"); !ok {
		t.Fatal("expected newest entry 'c' to remain")
	}
	obs.mu.Lock()
	evicted := obs.evicted
	obs.mu.Unlock()
	if evicted < 50 {
		t.Fatalf("evicted bytes = %d, want >= 50", evicted)
	}
}
