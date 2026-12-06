package viewcount

import (
	"context"
	"sync"
	"testing"
	"time"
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

type fakeFlusher struct {
	mu     sync.Mutex
	totals map[string]int64
	calls  int
}

func (f *fakeFlusher) FlushDeltas(_ context.Context, deltas map[string]int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.totals == nil {
		f.totals = map[string]int64{}
	}
	f.calls++
	for k, v := range deltas {
		f.totals[k] += v
	}
	return nil
}

func TestBufferDedupWindowExpiryLRUAndQuiesceFlush(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)}
	flusher := &fakeFlusher{}
	buf := NewWithFlusher(flusher, clk, Settings{
		DedupWindow:     6 * time.Hour,
		FlushInterval:   50 * time.Millisecond,
		MaxDedupEntries: 3,
		BatchTrigger:    10,
	})

	// Same logged-in user and same anonymous viewer deduplicate within 6h.
	if !buf.Record("v1", "acct:u1") {
		t.Fatal("first acct view should count")
	}
	if buf.Record("v1", "acct:u1") {
		t.Fatal("duplicate acct view within window must be deduplicated")
	}
	if !buf.Record("v1", "anon:h1") {
		t.Fatal("first anon view should count")
	}
	if buf.Record("v1", "anon:h1") {
		t.Fatal("duplicate anon view within window must be deduplicated")
	}

	// Window expiry allows re-counting.
	clk.Advance(6*time.Hour + time.Second)
	if !buf.Record("v1", "acct:u1") {
		t.Fatal("view after window expiry should count again")
	}

	// Bounded LRU evicts oldest entry when capacity (3) is exceeded.
	if !buf.Record("v2", "acct:u2") || !buf.Record("v3", "acct:u3") {
		t.Fatal("new keys should count")
	}
	// Capacity is 3: active keys are (v3/u3, v2/u2, v1/u1); (v1/anon:h1) was evicted.
	if !buf.Record("v1", "anon:h1") {
		t.Fatal("evicted anon key should count again")
	}

	// Quiesce seals new records and drains all pending deltas atomically.
	if err := buf.Quiesce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if buf.Record("v1", "acct:late") {
		t.Fatal("sealed buffer must reject new records")
	}
	if flusher.totals["v1"] != 4 || flusher.totals["v2"] != 1 || flusher.totals["v3"] != 1 {
		t.Fatalf("unexpected flushed totals: %+v", flusher.totals)
	}
}
