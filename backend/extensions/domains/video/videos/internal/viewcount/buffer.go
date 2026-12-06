// Package viewcount provides bounded in-memory view deduplication and async
// coalesced delta flushing with graceful shutdown drain.
package viewcount

import (
	"container/list"
	"context"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	DefaultDedupWindow     = 6 * time.Hour
	DefaultFlushInterval   = 3 * time.Second
	DefaultMaxDedupEntries = 200_000
	DefaultBatchTrigger    = 32
	maxPendingRetained     = 50_000
	flushTimeout           = 8 * time.Second
)

type Settings struct {
	DedupWindow     time.Duration
	FlushInterval   time.Duration
	MaxDedupEntries int
	BatchTrigger    int
}

type Flusher interface {
	FlushDeltas(ctx context.Context, deltas map[string]int64) error
}

type dedupItem struct {
	key       string
	expiresAt time.Time
}

type Buffer struct {
	flusher         Flusher
	clock           clock.Source
	dedupWindow     time.Duration
	flushInterval   time.Duration
	maxDedupEntries int
	batchTrigger    int

	mu      sync.Mutex
	sealed  bool
	order   *list.List
	seen    map[string]*list.Element
	pending map[string]int64

	wakeCh    chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
	started   bool
}

func NewWithFlusher(flusher Flusher, clk clock.Source, cfg Settings) *Buffer {
	if cfg.DedupWindow <= 0 {
		cfg.DedupWindow = DefaultDedupWindow
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = DefaultFlushInterval
	}
	if cfg.MaxDedupEntries <= 0 {
		cfg.MaxDedupEntries = DefaultMaxDedupEntries
	}
	if cfg.BatchTrigger <= 0 {
		cfg.BatchTrigger = DefaultBatchTrigger
	}
	return &Buffer{
		flusher:         flusher,
		clock:           clk,
		dedupWindow:     cfg.DedupWindow,
		flushInterval:   cfg.FlushInterval,
		maxDedupEntries: cfg.MaxDedupEntries,
		batchTrigger:    cfg.BatchTrigger,
		order:           list.New(),
		seen:            make(map[string]*list.Element),
		pending:         make(map[string]int64),
		wakeCh:          make(chan struct{}, 1),
		stopCh:          make(chan struct{}),
		doneCh:          make(chan struct{}),
	}
}

// Record deduplicates a view by (videoUUID, viewerKey) within the configured
// window and enqueues an async counter delta without blocking on storage I/O.
// Returns true when the view was accepted as a new counted view.
func (b *Buffer) Record(videoUUID, viewerKey string) bool {
	if b == nil || videoUUID == "" || viewerKey == "" {
		return false
	}
	now := clock.Now(b.clock)
	dedupKey := videoUUID + "\x00" + viewerKey

	b.mu.Lock()
	if b.sealed {
		b.mu.Unlock()
		return false
	}
	if elem, ok := b.seen[dedupKey]; ok {
		it := elem.Value.(*dedupItem)
		if now.Before(it.expiresAt) {
			b.order.MoveToFront(elem)
			b.mu.Unlock()
			return false
		}
		it.expiresAt = now.Add(b.dedupWindow)
		b.order.MoveToFront(elem)
	} else {
		elem := b.order.PushFront(&dedupItem{key: dedupKey, expiresAt: now.Add(b.dedupWindow)})
		b.seen[dedupKey] = elem
		for b.order.Len() > b.maxDedupEntries {
			tail := b.order.Back()
			if tail == nil {
				break
			}
			b.order.Remove(tail)
			delete(b.seen, tail.Value.(*dedupItem).key)
		}
	}
	b.pending[videoUUID]++
	trigger := len(b.pending) >= b.batchTrigger
	b.mu.Unlock()

	if trigger {
		select {
		case b.wakeCh <- struct{}{}:
		default:
		}
	}
	return true
}

func (b *Buffer) takePending() map[string]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) == 0 {
		return nil
	}
	batch := b.pending
	b.pending = make(map[string]int64)
	return batch
}

func (b *Buffer) restorePending(batch map[string]int64) {
	if len(batch) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, delta := range batch {
		if _, exists := b.pending[id]; !exists && len(b.pending) >= maxPendingRetained {
			continue
		}
		b.pending[id] += delta
	}
}

func (b *Buffer) FlushOnce(ctx context.Context) error {
	if b == nil || b.flusher == nil {
		return nil
	}
	batch := b.takePending()
	if len(batch) == 0 {
		return nil
	}
	writeCtx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	if err := b.flusher.FlushDeltas(writeCtx, batch); err != nil {
		b.restorePending(batch)
		return err
	}
	return nil
}

func (b *Buffer) run(ctx context.Context) {
	defer close(b.doneCh)
	ticker := time.NewTicker(b.flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-b.stopCh:
			return
		case <-b.wakeCh:
			_ = b.FlushOnce(ctx)
		case <-ticker.C:
			_ = b.FlushOnce(ctx)
		}
	}
}

func (b *Buffer) Quiesce(ctx context.Context) error {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	b.sealed = true
	wasStarted := b.started
	b.mu.Unlock()

	b.stopOnce.Do(func() { close(b.stopCh) })
	if wasStarted {
		select {
		case <-b.doneCh:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return b.FlushOnce(ctx)
}

func (b *Buffer) Unit(id string) host.Unit {
	return host.Unit{
		ID: id,
		Start: func(_ context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
			var startErr error
			b.startOnce.Do(func() {
				if err := tasks.Go("videos-views-flush", true, func(runCtx context.Context) error {
					b.run(runCtx)
					return nil
				}); err != nil {
					startErr = err
					return
				}
				b.mu.Lock()
				b.started = true
				b.mu.Unlock()
			})
			return startErr
		},
		Quiesce: b.Quiesce,
	}
}
