package tickets

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
)

type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// noopCacheFactory simulates HOTCACHE_ENABLED=false where Get always misses and Set is a no-op.
type noopCacheFactory struct{}

func (noopCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) {
	return noopNamespace{}, nil
}

type noopNamespace struct{}

func (noopNamespace) GetOrLoad(ctx context.Context, _ string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	entry, err := load(ctx)
	return entry.Value, err
}
func (noopNamespace) Get(context.Context, string) (any, bool)     { return nil, false }
func (noopNamespace) Set(context.Context, string, hotcache.Entry) {}
func (noopNamespace) Delete(string)                               {}
func (noopNamespace) Purge()                                      {}

func TestTicketSingleUseAtomicRedemptionAndExpiry(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	st, err := NewStore(Options{Clock: clk, TTL: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	grant, err := st.Issue(t.Context(), "acc-1", 42, []string{"user:acc-1", "video:v1"})
	if err != nil || grant.Ticket == "" {
		t.Fatalf("issue failed: grant=%+v err=%v", grant, err)
	}

	// Concurrent redemption: strictly 1 of 16 goroutines may succeed.
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if id, ok := st.Redeem(t.Context(), grant.Ticket); ok {
				if id.AccountID != "acc-1" || id.UID != 42 {
					t.Errorf("unexpected identity: %+v", id)
				}
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("expected exactly 1 atomic ticket redemption, got %d", wins.Load())
	}

	// Expired ticket must fail redemption.
	grant2, err := st.Issue(t.Context(), "acc-2", 99, []string{"user:acc-2"})
	if err != nil {
		t.Fatal(err)
	}
	clk.Advance(31 * time.Second)
	if _, ok := st.Redeem(t.Context(), grant2.Ticket); ok {
		t.Fatal("expected expired ticket redemption to fail")
	}
}

func TestCrossInstanceStatelessRedemptionAndNoopHotCache(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	sharedKey := []byte("0123456789abcdef0123456789abcdef")

	// Issuer simulates cmd/server; redeemer simulates independent cmd/realtime-gateway
	// with HOTCACHE_ENABLED=false (noop cache).
	issuer, err := NewStore(Options{
		Clock:      clk,
		HotCache:   noopCacheFactory{},
		SigningKey: sharedKey,
		TTL:        30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	redeemer, err := NewStore(Options{
		Clock:      clk,
		HotCache:   noopCacheFactory{},
		SigningKey: sharedKey,
		TTL:        30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	otherKeyStore, err := NewStore(Options{
		Clock:      clk,
		SigningKey: []byte("different-secret-key-must-reject!"),
		TTL:        30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	grant, err := issuer.Issue(t.Context(), "acc-cross-1", 10086, []string{"user:acc-cross-1", "room:lobby"})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	// Wrong signing key must reject.
	if _, ok := otherKeyStore.Redeem(t.Context(), grant.Ticket); ok {
		t.Fatal("ticket signed with another key must not redeem")
	}

	// Tampered signature must reject.
	tampered := grant.Ticket[:len(grant.Ticket)-2] + "AA"
	if tampered == grant.Ticket {
		tampered = strings.TrimSuffix(grant.Ticket, "AA") + "BB"
	}
	if _, ok := redeemer.Redeem(t.Context(), tampered); ok {
		t.Fatal("tampered ticket signature must not redeem")
	}

	// First redemption on independent gateway instance succeeds even with noop hotcache.
	id, ok := redeemer.Redeem(t.Context(), grant.Ticket)
	if !ok {
		t.Fatal("expected cross-instance ticket redemption to succeed")
	}
	if id.AccountID != "acc-cross-1" || id.UID != 10086 || len(id.Channels) != 2 {
		t.Fatalf("unexpected redeemed identity: %+v", id)
	}

	// Second redemption on the same gateway instance must fail (single-use tombstone).
	if _, ok := redeemer.Redeem(t.Context(), grant.Ticket); ok {
		t.Fatal("expected replay redemption on same gateway to fail")
	}
}

type sharedHotCacheFactory struct {
	mu         sync.Mutex
	namespaces map[string]*sharedNamespace
}

func newSharedHotCacheFactory() *sharedHotCacheFactory {
	return &sharedHotCacheFactory{
		namespaces: make(map[string]*sharedNamespace),
	}
}

func (f *sharedHotCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ns := f.namespaces[spec.Name]
	if ns == nil {
		ns = &sharedNamespace{
			entries:  make(map[string]any),
			inflight: make(map[string]*inflightCall),
		}
		f.namespaces[spec.Name] = ns
	}
	return ns, nil
}

type inflightCall struct {
	done chan struct{}
	val  any
	err  error
}

type sharedNamespace struct {
	mu       sync.Mutex
	entries  map[string]any
	inflight map[string]*inflightCall
}

func (n *sharedNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	v, ok := n.entries[key]
	return v, ok
}

func (n *sharedNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.entries[key] = entry.Value
}

func (n *sharedNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.entries, key)
}

func (n *sharedNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.entries)
}

func (n *sharedNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	n.mu.Lock()
	if v, ok := n.entries[key]; ok {
		n.mu.Unlock()
		return v, nil
	}
	if call, ok := n.inflight[key]; ok {
		n.mu.Unlock()
		<-call.done
		return call.val, call.err
	}
	call := &inflightCall{done: make(chan struct{})}
	n.inflight[key] = call
	n.mu.Unlock()

	entry, err := load(ctx)

	n.mu.Lock()
	if err == nil && entry.TTL >= 0 {
		n.entries[key] = entry.Value
	}
	call.val = entry.Value
	call.err = err
	delete(n.inflight, key)
	close(call.done)
	n.mu.Unlock()
	return call.val, call.err
}

type barrierNamespace struct {
	inner     hotcache.Namespace
	getBarrier sync.WaitGroup
	useBarrier atomic.Bool
}

func (b *barrierNamespace) Get(ctx context.Context, key string) (any, bool) {
	v, ok := b.inner.Get(ctx, key)
	if !ok && b.useBarrier.Load() {
		b.getBarrier.Done()
		b.getBarrier.Wait()
	}
	return v, ok
}
func (b *barrierNamespace) Set(ctx context.Context, key string, entry hotcache.Entry) {
	b.inner.Set(ctx, key, entry)
}
func (b *barrierNamespace) Delete(key string) { b.inner.Delete(key) }
func (b *barrierNamespace) Purge()            { b.inner.Purge() }
func (b *barrierNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	return b.inner.GetOrLoad(ctx, key, load)
}

type barrierFactory struct {
	ns *barrierNamespace
}

func (f barrierFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) {
	return f.ns, nil
}

func TestTicketSharedCacheEliminatesNonAtomicGetSetRace(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	sharedKey := []byte("0123456789abcdef0123456789abcdef")
	rawFactory := newSharedHotCacheFactory()
	rawNS, err := rawFactory.Namespace(hotcache.Spec{Name: CacheNamespaceName, MaxEntries: 1024, DefaultTTL: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	bNS := &barrierNamespace{inner: rawNS}
	bf := barrierFactory{ns: bNS}

	storeA, err := NewStore(Options{Clock: clk, HotCache: bf, SigningKey: sharedKey, TTL: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	storeB, err := NewStore(Options{Clock: clk, HotCache: bf, SigningKey: sharedKey, TTL: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	grant, err := storeA.Issue(t.Context(), "acc-race-1", 7, []string{"user:acc-race-1"})
	if err != nil {
		t.Fatal(err)
	}

	// If code used non-atomic Get + Set across storeA and storeB, both would observe Get miss simultaneously!
	bNS.getBarrier.Add(2)
	bNS.useBarrier.Store(true)

	var wins atomic.Int32
	var wg sync.WaitGroup
	for _, st := range []*Store{storeA, storeB} {
		wg.Go(func() {
			if _, ok := st.Redeem(t.Context(), grant.Ticket); ok {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if got := wins.Load(); got != 1 {
		t.Fatalf("non-atomic Get+Set race allowed %d redemptions of single-use ticket, want strictly 1", got)
	}

	// Deterministic replay rejection on both store instances after consumption.
	if _, ok := storeA.Consume(t.Context(), grant.Ticket); ok {
		t.Fatal("replayed Consume on storeA must be rejected")
	}
	if _, ok := storeB.Consume(t.Context(), grant.Ticket); ok {
		t.Fatal("replayed Consume on storeB must be rejected")
	}
}

func TestConcurrentTicketConsume64GoroutinesSingleWinner(t *testing.T) {
	clk := &fixedClock{now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	factory := newSharedHotCacheFactory()
	st, err := NewStore(Options{
		Clock:    clk,
		HotCache: factory,
		TTL:      30 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	grant, err := st.Issue(t.Context(), "acc-64", 6400, []string{"user:acc-64", "video:v64"})
	if err != nil {
		t.Fatal(err)
	}

	const workers = 64
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range workers {
		wg.Go(func() {
			<-start
			if id, ok := st.Consume(t.Context(), grant.Ticket); ok {
				if id.AccountID != "acc-64" || id.UID != 6400 {
					t.Errorf("unexpected identity: %+v", id)
				}
				wins.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()

	if got := wins.Load(); got != 1 {
		t.Fatalf("Consume winners = %d across %d racing goroutines, want strictly 1", got, workers)
	}
	if _, ok := st.Consume(t.Context(), grant.Ticket); ok {
		t.Fatal("subsequent replay of consumed ticket must fail")
	}
}
