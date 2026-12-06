// Package viewcount provides bounded view deduplication backed by hotcache TTL
// namespaces and async coalesced delta flushing with graceful shutdown drain.
package viewcount

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	DedupNamespaceName     = "videos-view-dedup"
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

// fallbackDedup provides a small self-contained bounded TTL set when hotcache
// is omitted from a minimal host profile or standalone unit test.
type fallbackSlot struct {
	expiresAt time.Time
	seq       uint64
}

type fallbackDedup struct {
	mu         sync.Mutex
	maxEntries int
	seq        uint64
	entries    map[string]fallbackSlot
}

func newFallbackDedup(maxEntries int) *fallbackDedup {
	return &fallbackDedup{
		maxEntries: maxEntries,
		entries:    make(map[string]fallbackSlot),
	}
}

func (d *fallbackDedup) admit(key string, now time.Time, window time.Duration) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if cur, ok := d.entries[key]; ok && now.Before(cur.expiresAt) {
		d.seq++
		cur.seq = d.seq
		d.entries[key] = cur
		return false
	}
	d.seq++
	d.entries[key] = fallbackSlot{expiresAt: now.Add(window), seq: d.seq}
	for len(d.entries) > d.maxEntries {
		var victimKey string
		var victimSeq uint64
		expiredFound := false
		for k, slot := range d.entries {
			if k == key {
				continue
			}
			if !now.Before(slot.expiresAt) {
				victimKey = k
				expiredFound = true
				break
			}
			if victimKey == "" || slot.seq < victimSeq {
				victimKey = k
				victimSeq = slot.seq
			}
		}
		if victimKey == "" {
			break
		}
		delete(d.entries, victimKey)
		if expiredFound && len(d.entries) <= d.maxEntries {
			break
		}
	}
	return true
}

type Buffer struct {
	flusher       Flusher
	clock         clock.Source
	dedupNS       hotcache.Namespace
	fallback      *fallbackDedup
	dedupWindow   time.Duration
	flushInterval time.Duration
	batchTrigger  int

	sealed atomic.Bool

	mu      sync.Mutex
	pending map[string]int64
	started bool

	wakeCh    chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
}

func NewWithFlusher(flusher Flusher, clk clock.Source, cfg Settings) *Buffer {
	return NewWithCache(flusher, clk, nil, cfg)
}

func NewWithCache(flusher Flusher, clk clock.Source, dedupNS hotcache.Namespace, cfg Settings) *Buffer {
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
	var fb *fallbackDedup
	if dedupNS == nil {
		fb = newFallbackDedup(cfg.MaxDedupEntries)
	}
	return &Buffer{
		flusher:       flusher,
		clock:         clk,
		dedupNS:       dedupNS,
		fallback:      fb,
		dedupWindow:   cfg.DedupWindow,
		flushInterval: cfg.FlushInterval,
		batchTrigger:  cfg.BatchTrigger,
		pending:       make(map[string]int64),
		wakeCh:        make(chan struct{}, 1),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
}

func (b *Buffer) admitDedup(dedupKey string) bool {
	if b.dedupNS != nil {
		ctx := context.Background()
		if _, seen := b.dedupNS.Get(ctx, dedupKey); seen {
			return false
		}
		b.dedupNS.Set(ctx, dedupKey, hotcache.Entry{Value: struct{}{}, TTL: b.dedupWindow})
		return true
	}
	return b.fallback.admit(dedupKey, clock.Now(b.clock), b.dedupWindow)
}

// Record deduplicates a view by (videoUUID, viewerKey) within the configured
// window and enqueues an async counter delta without blocking on storage I/O.
func (b *Buffer) Record(videoUUID, viewerKey string) bool {
	if b == nil || videoUUID == "" || viewerKey == "" || b.sealed.Load() {
		return false
	}
	if !b.admitDedup(videoUUID + "\x00" + viewerKey) {
		return false
	}

	b.mu.Lock()
	if b.sealed.Load() {
		b.mu.Unlock()
		return false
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
			_ = b.FlushOnce(ctx) // Failed batches are restored to b.pending for retry or Quiesce drain.
		case <-ticker.C:
			_ = b.FlushOnce(ctx) // Failed batches are restored to b.pending for retry or Quiesce drain.
		}
	}
}

func (b *Buffer) Quiesce(ctx context.Context) error {
	if b == nil {
		return nil
	}
	b.sealed.Store(true)
	b.mu.Lock()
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
