package pool_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/pool"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func TestEpochPoolHotSwapAndReferenceDraining(t *testing.T) {
	p := pool.New[string](pool.Options{
		Slot:         storage.RoleCache,
		Scope:        "cachestore",
		DrainTimeout: 2 * time.Second,
	})

	if _, err := p.Acquire(); !errors.Is(err, pool.ErrNotInitialized) {
		t.Fatalf("expected ErrNotInitialized, got %v", err)
	}

	var gen1Closed atomic.Bool
	var gen2Closed atomic.Bool

	gen1, err := p.Swap("mem-1", "memory", "fp-1", "v1", func(context.Context) error {
		gen1Closed.Store(true)
		return nil
	})
	if err != nil || gen1 != 1 {
		t.Fatalf("Swap gen1 = (%d, %v), want (1, nil)", gen1, err)
	}

	// Pin gen1 before swapping to gen2.
	lease1, err := p.Acquire()
	if err != nil {
		t.Fatalf("Acquire gen1: %v", err)
	}
	if lease1.Value() != "v1" || lease1.Gen() != 1 {
		t.Fatalf("unexpected lease1: val=%q gen=%d", lease1.Value(), lease1.Gen())
	}

	gen2, err := p.Swap("redis-1", "redis", "fp-2", "v2", func(context.Context) error {
		gen2Closed.Store(true)
		return nil
	})
	if err != nil || gen2 != 2 {
		t.Fatalf("Swap gen2 = (%d, %v), want (2, nil)", gen2, err)
	}

	// While lease1 is still held, gen1 must NOT be closed yet, while new callers get gen2.
	if gen1Closed.Load() {
		t.Fatal("gen1 closed prematurely while lease1 was still pinned")
	}
	st := p.Status("memory")
	if st.ActiveGeneration != 2 || st.StoreID != "redis-1" || st.DrainingGenerations != 1 {
		t.Fatalf("unexpected status during drain: %+v", st)
	}

	lease2, err := p.Acquire()
	if err != nil || lease2.Value() != "v2" {
		t.Fatalf("Acquire gen2 = (%v, %v), want v2", lease2, err)
	}

	// Release lease1 (and test idempotency) -> gen1 should drain and close promptly.
	lease1.Release()
	lease1.Release()

	deadline := time.Now().Add(time.Second)
	for !gen1Closed.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !gen1Closed.Load() {
		t.Fatal("gen1 failed to close after last lease released")
	}

	// Concurrent acquisitions under close.
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l, aErr := p.Acquire(); aErr == nil {
				time.Sleep(2 * time.Millisecond)
				l.Release()
			}
		}()
	}
	lease2.Release()
	wg.Wait()

	if err := p.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !gen2Closed.Load() {
		t.Fatal("gen2 failed to close on pool Close")
	}
	if _, err := p.Acquire(); !errors.Is(err, pool.ErrClosed) {
		t.Fatalf("expected ErrClosed after Close, got %v", err)
	}
}
