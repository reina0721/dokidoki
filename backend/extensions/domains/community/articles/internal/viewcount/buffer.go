// Package viewcount implements a 16-shard bounded view deduplicator and async
// coalesced delta flusher for domains.articles with graceful Quiesce shutdown drain.
package viewcount

import (
	"context"
	"hash/fnv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	DedupNamespaceName     = "articles-view-dedup"
	ShardCount             = 16
	DefaultDedupWindow     = 6 * time.Hour
	DefaultFlushInterval   = 3 * time.Second
	DefaultMaxDedupEntries = 65_536
	DefaultBatchTrigger    = 32
	maxPendingPerShard     = 4_096
	flushTimeout           = 8 * time.Second
)

type Settings struct {
	DedupWindow     time.Duration
	FlushInterval   time.Duration
	MaxDedupEntries int
	BatchTrigger    int
}

type Flusher interface {
	FlushViewDeltas(ctx context.Context, deltas map[string]int64) error
}

type fallbackSlot struct {
	expiresAt time.Time
	seq       uint64
}

type shard struct {
	mu         sync.Mutex
	maxEntries int
	seq        uint64
	dedup      map[string]fallbackSlot
	pending    map[string]int64
}

func shardIndex(key string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	return int(h.Sum32() % ShardCount)
}

func (s *shard) admitFallback(key string, now time.Time, window time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.dedup[key]; ok && now.Before(cur.expiresAt) {
		s.seq++
		cur.seq = s.seq
		s.dedup[key] = cur
		return false
	}
	s.seq++
	s.dedup[key] = fallbackSlot{expiresAt: now.Add(window), seq: s.seq}
	for len(s.dedup) > s.maxEntries {
		var victimKey string
		var victimSeq uint64
		for k, slot := range s.dedup {
			if k == key {
				continue
			}
			if !now.Before(slot.expiresAt) {
				victimKey = k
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
		delete(s.dedup, victimKey)
	}
	return true
}

type Buffer struct {
	flusher       Flusher
	clock         clock.Source
	dedupNS       hotcache.Namespace
	dedupWindow   time.Duration
	flushInterval time.Duration
	batchTrigger  int

	shards      [ShardCount]shard
	pendingKeys atomic.Int64
	sealed      atomic.Bool

	stateMu   sync.Mutex
	started   bool
	wakeCh    chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
}

func New(flusher Flusher, clk clock.Source, dedupNS hotcache.Namespace, cfg Settings) *Buffer {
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
	perShardCap := max(cfg.MaxDedupEntries/ShardCount, 64)
	b := &Buffer{
		flusher:       flusher,
		clock:         clk,
		dedupNS:       dedupNS,
		dedupWindow:   cfg.DedupWindow,
		flushInterval: cfg.FlushInterval,
		batchTrigger:  cfg.BatchTrigger,
		wakeCh:        make(chan struct{}, 1),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
	for i := 0; i < ShardCount; i++ {
		b.shards[i] = shard{
			maxEntries: perShardCap,
			dedup:      make(map[string]fallbackSlot),
			pending:    make(map[string]int64),
		}
	}
	return b
}

// Record deduplicates a view by (articleID, viewerKey) within the 6h window and
// enqueues an async counter delta across 16 lock-striped shards.
func (b *Buffer) Record(articleID, viewerKey string) bool {
	if b == nil || articleID == "" || viewerKey == "" || b.sealed.Load() {
		return false
	}
	dedupKey := articleID + "\x00" + viewerKey
	idx := shardIndex(dedupKey)

	if b.dedupNS != nil {
		ctx := context.Background()
		if _, seen := b.dedupNS.Get(ctx, dedupKey); seen {
			return false
		}
		b.dedupNS.Set(ctx, dedupKey, hotcache.Entry{Value: struct{}{}, TTL: b.dedupWindow})
	} else {
		if !b.shards[idx].admitFallback(dedupKey, clock.Now(b.clock), b.dedupWindow) {
			return false
		}
	}

	sh := &b.shards[shardIndex(articleID)]
	sh.mu.Lock()
	if b.sealed.Load() {
		sh.mu.Unlock()
		return false
	}
	_, existed := sh.pending[articleID]
	sh.pending[articleID]++
	sh.mu.Unlock()

	var totalPending int64
	if !existed {
		totalPending = b.pendingKeys.Add(1)
	} else {
		totalPending = b.pendingKeys.Load()
	}
	if totalPending >= int64(b.batchTrigger) {
		select {
		case b.wakeCh <- struct{}{}:
		default:
		}
	}
	return true
}

func (b *Buffer) takePending() map[string]int64 {
	var merged map[string]int64
	var drainedKeys int64
	for i := 0; i < ShardCount; i++ {
		sh := &b.shards[i]
		sh.mu.Lock()
		if len(sh.pending) > 0 {
			if merged == nil {
				merged = make(map[string]int64, len(sh.pending)*2)
			}
			for id, delta := range sh.pending {
				merged[id] += delta
			}
			drainedKeys += int64(len(sh.pending))
			sh.pending = make(map[string]int64)
		}
		sh.mu.Unlock()
	}
	if drainedKeys > 0 {
		b.pendingKeys.Add(-drainedKeys)
	}
	return merged
}

func (b *Buffer) restorePending(batch map[string]int64) {
	for id, delta := range batch {
		sh := &b.shards[shardIndex(id)]
		sh.mu.Lock()
		_, existed := sh.pending[id]
		if existed || len(sh.pending) < maxPendingPerShard {
			sh.pending[id] += delta
			if !existed {
				b.pendingKeys.Add(1)
			}
		}
		sh.mu.Unlock()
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
	if err := b.flusher.FlushViewDeltas(writeCtx, batch); err != nil {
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
	b.sealed.Store(true)
	b.stateMu.Lock()
	wasStarted := b.started
	b.stateMu.Unlock()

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
				if err := tasks.Go("articles-views-flush", true, func(runCtx context.Context) error {
					b.run(runCtx)
					return nil
				}); err != nil {
					startErr = err
					return
				}
				b.stateMu.Lock()
				b.started = true
				b.stateMu.Unlock()
			})
			return startErr
		},
		Quiesce: b.Quiesce,
	}
}
