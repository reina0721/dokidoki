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
