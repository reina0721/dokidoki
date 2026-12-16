package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realtime"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/system/hotcache/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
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
func (o *fakeObserver) Active(context.Context, string, int64)                     {}
func (o *fakeObserver) Extract(ctx context.Context, _, _ string) context.Context { return ctx }
func (o *fakeObserver) Inject(context.Context, string) string                    { return "" }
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
		DefaultTTL: 30 * time.Second,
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
	var gotOpOwner atomic.Value
	loader := func(ctx context.Context) (string, error) {
		if info, ok := operation.From(ctx); ok {
			gotOpOwner.Store(info.Owner)
		}
		if loads.Add(1) == 1 {
			close(started)
		}
		<-release
		return "v1", nil
	}

	leaderCtx, cancelLeader := context.WithCancel(operation.With(context.Background(), operation.Info{
		Owner: "videos",
		Name:  "GET /api/v1/videos/{videoRef}",
	}))
	var wg sync.WaitGroup
	var leaderErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, leaderErr = hotcache.GetOrLoad(leaderCtx, ns, "k1", loader)
	}()
	<-started

	const followers = 20
	results := make([]string, followers)
	errs := make([]error, followers)
	for i := 0; i < followers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			results[idx], errs[idx] = hotcache.GetOrLoad(context.Background(), ns, "k1", loader)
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
	if gotOpOwner.Load() != "videos" {
		t.Fatalf("operation.Info owner = %v, want \"videos\"", gotOpOwner.Load())
	}
	for i := 0; i < followers; i++ {
		if errs[i] != nil || results[i] != "v1" {
			t.Fatalf("follower %d got (%q, %v), want (\"v1\", nil)", i, results[i], errs[i])
		}
	}
	// Subsequent read hits L1 cache directly.
	val, err := hotcache.GetOrLoad(context.Background(), ns, "k1", func(context.Context) (string, error) {
		t.Fatal("unexpected cache miss")
		return "", nil
	})
	if err != nil || val != "v1" {
		t.Fatalf("cached read got (%q, %v)", val, err)
	}
	// Advance past TTL -> cache expires and reloads.
	clk.Advance(31 * time.Second)
	val, err = hotcache.GetOrLoad(context.Background(), ns, "k1", func(context.Context) (string, error) {
		return "v2", nil
	})
	if err != nil || val != "v2" {
		t.Fatalf("post-expiry read got (%q, %v), want (\"v2\", nil)", val, err)
	}
}

func TestDeleteAndPurgeSupersedeInFlightLoad(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	obs := newFakeObserver()
	f := store.NewFactory(store.Settings{Enabled: true}, clk, obs)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "accounts-session",
		MaxEntries: 16,
		DefaultTTL: 15 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Delete(key) supersedes an in-flight load for that key.
	started1 := make(chan struct{})
	release1 := make(chan struct{})
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		_, _ = hotcache.GetOrLoad(context.Background(), ns, "tok-1", func(context.Context) (string, error) {
			close(started1)
			<-release1
			return "stale-1", nil
		})
	}()
	<-started1
	ns.Delete("tok-1")
	close(release1)
	<-done1

	if _, ok := ns.Get(context.Background(), "tok-1"); ok {
		t.Fatal("stale Delete-superseded entry must NOT be populated in cache")
	}

	// 2. Purge() supersedes an in-flight load across the namespace.
	started2 := make(chan struct{})
	release2 := make(chan struct{})
	done2 := make(chan struct{})
	go func() {
		defer close(done2)
		_, _ = hotcache.GetOrLoad(context.Background(), ns, "tok-2", func(context.Context) (string, error) {
			close(started2)
			<-release2
			return "stale-2", nil
		})
	}()
	<-started2
	ns.Purge()
	close(release2)
	<-done2

	if _, ok := ns.Get(context.Background(), "tok-2"); ok {
		t.Fatal("stale Purge-superseded entry must NOT be populated in cache")
	}

	obs.mu.Lock()
	superseded := obs.outcomes["superseded"]
	obs.mu.Unlock()
	if superseded != 2 {
		t.Fatalf("superseded count = %d, want 2", superseded)
	}
}

func TestPureEntryCountModeSkipsFakeEvictedBytes(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	obs := newFakeObserver()
	f := store.NewFactory(store.Settings{Enabled: true}, clk, obs)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "votes-summary",
		MaxEntries: 4,
		DefaultTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		ns.Set(context.Background(), fmt.Sprintf("k-%d", i), hotcache.Entry{Value: i})
	}
	obs.mu.Lock()
	evictedBytes := obs.evicted
	obs.mu.Unlock()
	if evictedBytes != 0 {
		t.Fatalf("pure MaxEntries mode emitted %d fake evicted_bytes, want 0", evictedBytes)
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
	ns.Set(context.Background(), "c", hotcache.Entry{Value: 3, Bytes: 50}) // exceeds MaxBytes=100 & MaxEntries=2
	if _, ok := ns.Get(context.Background(), "c"); !ok {
		t.Fatal("expected newest entry 'c' to remain")
	}
	present := 0
	for _, k := range []string{"a", "b", "c"} {
		if _, ok := ns.Get(context.Background(), k); ok {
			present++
		}
	}
	if present > 2 {
		t.Fatalf("present entries = %d, want <= 2", present)
	}
	obs.mu.Lock()
	evicted := obs.evicted
	obs.mu.Unlock()
	if evicted < 50 {
		t.Fatalf("evicted bytes = %d, want >= 50", evicted)
	}
}

func TestQuiesceCloseCancelsInFlightLoadsAndDrainsCleanly(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	f := store.NewFactory(store.Settings{Enabled: true}, clk, newFakeObserver())

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "blocking-policy",
		MaxEntries: 32,
		DefaultTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	ns.Set(context.Background(), "warm", hotcache.Entry{Value: "cached"})

	started := make(chan struct{})
	loaderExited := make(chan struct{})
	go func() {
		defer close(loaderExited)
		_, _ = hotcache.GetOrLoad(context.Background(), ns, "inflight", func(loadCtx context.Context) (string, error) {
			close(started)
			<-loadCtx.Done()
			return "", loadCtx.Err()
		})
	}()
	<-started

	closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := f.Close(closeCtx); err != nil {
		t.Fatalf("Factory.Close failed: %v", err)
	}
	<-loaderExited

	if _, ok := ns.Get(context.Background(), "warm"); ok {
		t.Fatal("expected Close to purge cached entries")
	}
}

func TestWTinyLFUScanResistanceRetainsHotWorkingSet(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	f := store.NewFactory(store.Settings{Enabled: true}, clk, nil)
	t.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "scan-guard",
		MaxEntries: 200,
		DefaultTTL: 10 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}

	const hotCount = 100
	ctx := context.Background()
	for i := 0; i < hotCount; i++ {
		key := fmt.Sprintf("hot-%d", i)
		ns.Set(ctx, key, hotcache.Entry{Value: i})
	}
	// Establish high access frequency on the hot working set.
	for round := 0; round < 32; round++ {
		for i := 0; i < hotCount; i++ {
			_, _ = ns.Get(ctx, fmt.Sprintf("hot-%d", i))
		}
	}

	// Simulate a sequential crawler/maintenance scan over 10,000 one-off cold keys
	// (50x total cache capacity), which would wipe 100% of a classical LRU cache.
	for i := 0; i < 10_000; i++ {
		ns.Set(ctx, fmt.Sprintf("cold-scan-%d", i), hotcache.Entry{Value: i})
	}

	retained := 0
	for i := 0; i < hotCount; i++ {
		if _, ok := ns.Get(ctx, fmt.Sprintf("hot-%d", i)); ok {
			retained++
		}
	}
	if retained <= 95 {
		t.Fatalf("W-TinyLFU retained %d/%d hot keys (%.1f%%), want > 95%%", retained, hotCount, float64(retained))
	}
}

type testCoherenceBroker struct {
	mu       sync.RWMutex
	handlers map[string]map[int]func(context.Context, []byte)
	nextID   int
}

func newTestCoherenceBroker() *testCoherenceBroker {
	return &testCoherenceBroker{handlers: map[string]map[int]func(context.Context, []byte){}}
}

func (b *testCoherenceBroker) Publish(ctx context.Context, channel string, payload []byte) error {
	b.mu.RLock()
	var list []func(context.Context, []byte)
	for _, fn := range b.handlers[channel] {
		list = append(list, fn)
	}
	b.mu.RUnlock()
	for _, fn := range list {
		cp := append([]byte(nil), payload...)
		fn(ctx, cp)
	}
	return nil
}

func (b *testCoherenceBroker) Subscribe(_ context.Context, channel string, handler func(context.Context, []byte)) (func(), error) {
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	if b.handlers[channel] == nil {
		b.handlers[channel] = map[int]func(context.Context, []byte){}
	}
	b.handlers[channel][id] = handler
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		delete(b.handlers[channel], id)
		b.mu.Unlock()
	}, nil
}

var _ realtime.Broker = (*testCoherenceBroker)(nil)

type testTopologyRouter struct {
	mu   sync.RWMutex
	top  storage.Topology
	subs []func(storage.Topology)
}

func (r *testTopologyRouter) ClusterMode() storage.ClusterMode { return storage.ClusterSingleNode }
func (r *testTopologyRouter) Snapshot() storage.Topology {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.top.Clone()
}
func (r *testTopologyRouter) Subscribe(fn func(storage.Topology)) func() {
	r.mu.Lock()
	r.subs = append(r.subs, fn)
	r.mu.Unlock()
	return func() {}
}
func (r *testTopologyRouter) ResolveRole(role string) (storage.Endpoint, bool) {
	return r.Snapshot().ResolveRole(role)
}
func (r *testTopologyRouter) ResolveExtension(id, g string, s ...storage.EngineKind) (storage.Endpoint, error) {
	return r.Snapshot().ResolveExtension(id, g, s...)
}
func (r *testTopologyRouter) StoresByKind(k storage.EngineKind) []storage.Endpoint {
	return r.Snapshot().StoresByKind(k)
}
func (r *testTopologyRouter) RedactedView() storage.TopologyView { return r.Snapshot().RedactedView() }
func (r *testTopologyRouter) publish(next storage.Topology) {
	r.mu.Lock()
	r.top = next.Clone()
	var subs []func(storage.Topology)
	subs = append(subs, r.subs...)
	r.mu.Unlock()
	for _, fn := range subs {
		fn(next.Clone())
	}
}

func TestCrossProcessBrokerCoherenceAndTopologySwapFlush(t *testing.T) {
	ctx := context.Background()
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	broker := newTestCoherenceBroker()

	router := &testTopologyRouter{
		top: storage.Topology{
			ClusterMode: storage.ClusterSingleNode,
			Stores: map[string]storage.Endpoint{
				"db-a":   {ID: "db-a", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal, Path: "/data/a.db"},
				"db-b":   {ID: "db-b", Driver: "postgres", Kind: storage.KindRelational, Locality: storage.LocalityNetworkShared, URI: "postgres://db/b"},
				"blob-1": {ID: "blob-1", Driver: "localfs", Kind: storage.KindBlob, Locality: storage.LocalityEmbeddedLocal, Path: "/data/blobs1"},
				"blob-2": {ID: "blob-2", Driver: "localfs", Kind: storage.KindBlob, Locality: storage.LocalityEmbeddedLocal, Path: "/data/blobs2"},
			},
			Bindings: storage.Bindings{Default: "db-a", Blob: "blob-1"},
		},
	}

	serverF := store.NewFactory(store.Settings{Enabled: true}, clk, nil)
	t.Cleanup(func() { _ = serverF.Close(ctx) })
	if err := serverF.SetBroker(ctx, broker); err != nil {
		t.Fatalf("serverF.SetBroker: %v", err)
	}
	serverF.WatchTopology(router)

	gatewayF := store.NewFactory(store.Settings{Enabled: true}, clk, nil)
	t.Cleanup(func() { _ = gatewayF.Close(ctx) })
	if err := gatewayF.SetBroker(ctx, broker); err != nil {
		t.Fatalf("gatewayF.SetBroker: %v", err)
	}

	opsF := store.NewFactory(store.Settings{Enabled: true}, clk, nil)
	if err := opsF.SetBroker(ctx, broker); err != nil {
		t.Fatalf("opsF.SetBroker: %v", err)
	}

	specA := hotcache.Spec{Name: "rbac-roles", MaxEntries: 64, DefaultTTL: time.Minute}
	specB := hotcache.Spec{Name: "profiles-summary", MaxEntries: 64, DefaultTTL: time.Minute}

	srvA, err := serverF.Namespace(specA)
	if err != nil {
		t.Fatal(err)
	}
	srvB, err := serverF.Namespace(specB)
	if err != nil {
		t.Fatal(err)
	}
	gwA, err := gatewayF.Namespace(specA)
	if err != nil {
		t.Fatal(err)
	}
	gwB, err := gatewayF.Namespace(specB)
	if err != nil {
		t.Fatal(err)
	}
	opsA, err := opsF.Namespace(specA)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Delete(key) in dokidoki-ops invalidates that exact key across server and realtime-gateway.
	srvA.Set(ctx, "u1", hotcache.Entry{Value: "admin-old"})
	srvA.Set(ctx, "u2", hotcache.Entry{Value: "member"})
	gwA.Set(ctx, "u1", hotcache.Entry{Value: "admin-old"})
	opsA.Delete("u1")

	if _, ok := srvA.Get(ctx, "u1"); ok {
		t.Fatal("expected cross-process Delete(u1) to evict server cache entry")
	}
	if _, ok := gwA.Get(ctx, "u1"); ok {
		t.Fatal("expected cross-process Delete(u1) to evict gateway cache entry")
	}
	if _, ok := srvA.Get(ctx, "u2"); !ok {
		t.Fatal("expected unrelated key u2 to remain cached")
	}

	// 2. Closing dokidoki-ops must NOT broadcast a purge that wipes live server/gateway caches.
	if err := opsF.Close(ctx); err != nil {
		t.Fatalf("opsF.Close: %v", err)
	}
	if _, ok := srvA.Get(ctx, "u2"); !ok {
		t.Fatal("closing one replica must not wipe sibling replicas' L1 caches")
	}

	// 3. Purge() on server namespace A wipes namespace A on gateway without touching namespace B.
	gwA.Set(ctx, "u2", hotcache.Entry{Value: "member"})
	srvB.Set(ctx, "p1", hotcache.Entry{Value: "profile-1"})
	gwB.Set(ctx, "p1", hotcache.Entry{Value: "profile-1"})
	srvA.Purge()

	if _, ok := gwA.Get(ctx, "u2"); ok {
		t.Fatal("expected cross-process Purge() to clear gateway namespace A")
	}
	if _, ok := gwB.Get(ctx, "p1"); !ok {
		t.Fatal("expected Purge() on namespace A to preserve namespace B")
	}

	// 4. Unrelated blob topology swap must NOT flush datastore read caches.
	blobSwap := router.Snapshot()
	blobSwap.Version = 2
	blobSwap.Bindings.Blob = "blob-2"
	router.publish(blobSwap)
	if _, ok := srvB.Get(ctx, "p1"); !ok {
		t.Fatal("expected blob-only topology change not to flush L1 datastore caches")
	}

	// 5. Underlying datastore binding swap (db-a -> db-b) flushes all namespaces locally AND across broker peers!
	dbSwap := router.Snapshot()
	dbSwap.Version = 3
	dbSwap.Bindings.Default = "db-b"
	router.publish(dbSwap)

	if _, ok := srvB.Get(ctx, "p1"); ok {
		t.Fatal("expected datastore epoch swap to flush server L1 cache")
	}
	if _, ok := gwB.Get(ctx, "p1"); ok {
		t.Fatal("expected datastore epoch swap FlushAll broadcast to flush gateway L1 cache")
	}
}

func BenchmarkGetOrLoadHit(b *testing.B) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)}
	f := store.NewFactory(store.Settings{Enabled: true}, clk, nil)
	b.Cleanup(func() { _ = f.Close(context.Background()) })

	ns, err := f.Namespace(hotcache.Spec{
		Name:       "bench-hit",
		MaxEntries: 1024,
		DefaultTTL: time.Minute,
	})
	if err != nil {
		b.Fatal(err)
	}
	ctx := context.Background()
	ns.Set(ctx, "hot-key", hotcache.Entry{Value: "payload"})

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			v, err := hotcache.GetOrLoad(ctx, ns, "hot-key", func(context.Context) (string, error) {
				return "payload", nil
			})
			if err != nil || v != "payload" {
				b.Fatalf("unexpected result: (%q, %v)", v, err)
			}
		}
	})
}
