// Package progress implements a sharded high-frequency coalescing buffer for per-part playback progress sync.
package progress

import (
	"context"
	"errors"
	"hash/maphash"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	numShards            = 16
	maxPendingPerShard   = 512
	defaultFlushInterval = 250 * time.Millisecond
	flushWriteTimeout    = 8 * time.Second
)

var ErrClosed = errors.New("playback progress buffer is not accepting writes")

// BackingStore is the durable persistence port flushed to by Buffer.
type BackingStore interface {
	UpsertProgressBatch(ctx context.Context, items []api.ProgressSyncInput) error
	GetProgress(ctx context.Context, accountID, videoUUID string) (api.PlaybackProgress, bool, error)
	ListProgress(ctx context.Context, accountID string, page, pageSize int) ([]api.PlaybackProgress, int64, error)
}

type progressKey struct {
	accountID string
	videoUUID string
	partID    string
}

type shard struct {
	mu       sync.Mutex
	active   bool
	closed   bool
	pending  map[progressKey]api.ProgressSyncInput
	inFlight map[progressKey]api.ProgressSyncInput
	dirty    chan struct{}
	stopCh   chan struct{}
	done     chan struct{}
}

// Buffer coalesces high-frequency playback progress pings per (accountId, videoUuid, partId)
// while enforcing monotonic clientUpdatedAt ordering and draining cleanly on Quiesce.
type Buffer struct {
	storage       BackingStore
	observer      telemetry.Observer
	flushInterval time.Duration
	seed          maphash.Seed
	shards        [numShards]*shard
}

type Options struct {
	FlushInterval time.Duration
}

func New(storage BackingStore, observer telemetry.Observer) *Buffer {
	return NewWithOptions(storage, observer, Options{})
}

func NewWithOptions(storage BackingStore, observer telemetry.Observer, opts Options) *Buffer {
	interval := opts.FlushInterval
	if interval <= 0 {
		interval = defaultFlushInterval
	}
	b := &Buffer{
		storage:       storage,
		observer:      observer,
		flushInterval: interval,
		seed:          maphash.MakeSeed(),
	}
	for i := range b.shards {
		b.shards[i] = &shard{
			pending:  make(map[progressKey]api.ProgressSyncInput),
			inFlight: make(map[progressKey]api.ProgressSyncInput),
			dirty:    make(chan struct{}, 1),
			stopCh:   make(chan struct{}),
			done:     make(chan struct{}),
		}
	}
	return b
}

func (b *Buffer) Unit(id string) host.Unit {
	return host.Unit{
		ID:      id,
		Start:   b.start,
		Quiesce: b.quiesce,
	}
}

func (b *Buffer) start(ctx context.Context, _ host.ResourceScope, tasks host.TaskScope) error {
	for i, s := range b.shards {
		s.mu.Lock()
		if s.active || s.closed {
			s.mu.Unlock()
			return ErrClosed
		}
		if err := tasks.Go("progress-flush-"+strconv.Itoa(i), true, func(taskCtx context.Context) error {
			return b.runShard(taskCtx, s)
		}); err != nil {
			s.mu.Unlock()
			_ = b.quiesce(ctx) // Drain already started shards before returning startup error.
			return err
		}
		s.active = true
		s.mu.Unlock()
	}
	return nil
}

// quiesce stops new write admission first, wakes every shard worker to flush all pending writes
// while downstream storage is still open, and waits for full drain completion.
func (b *Buffer) quiesce(ctx context.Context) error {
	for _, s := range b.shards {
		s.mu.Lock()
		if !s.closed {
			s.closed = true
			close(s.stopCh)
		}
		s.mu.Unlock()
	}
	for _, s := range b.shards {
		s.mu.Lock()
		active := s.active
		s.mu.Unlock()
		if !active {
			continue
		}
		select {
		case <-s.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (b *Buffer) runShard(ctx context.Context, s *shard) error {
	defer close(s.done)
	ticker := time.NewTicker(b.flushInterval)
	defer ticker.Stop()

	flushOnce := func(flushCtx context.Context) {
		batch := b.takeBatch(s)
		if len(batch) == 0 {
			return
		}
		writeCtx, cancel := context.WithTimeout(flushCtx, flushWriteTimeout)
		err := b.storage.UpsertProgressBatch(writeCtx, batch)
		cancel()
		b.finishBatch(s, batch, err)
	}

	for {
		select {
		case <-s.stopCh:
			// Final drain executes during Quiesce before taskCtx is canceled and before storage closes.
			drainCtx := ctx
			if drainCtx.Err() != nil {
				drainCtx = context.Background()
			}
			flushOnce(drainCtx)
			return nil
		case <-ctx.Done():
			flushOnce(context.Background())
			return nil
		case <-ticker.C:
			flushOnce(ctx)
		case <-s.dirty:
			// Wait for either the next tick or immediate stop so rapid bursts coalesce into a single DB write.
			select {
			case <-s.stopCh:
				drainCtx := ctx
				if drainCtx.Err() != nil {
					drainCtx = context.Background()
				}
				flushOnce(drainCtx)
				return nil
			case <-ctx.Done():
				flushOnce(context.Background())
				return nil
			case <-ticker.C:
				flushOnce(ctx)
			}
		}
	}
}

type videoShardKey struct {
	accountID string
	videoUUID string
}

func (b *Buffer) takeBatch(s *shard) []api.ProgressSyncInput {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		return nil
	}
	batch := make([]api.ProgressSyncInput, 0, len(s.pending))
	for k, v := range s.pending {
		batch = append(batch, v)
		s.inFlight[k] = v
	}
	clear(s.pending)
	slices.SortFunc(batch, func(a, b api.ProgressSyncInput) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt < b.UpdatedAt {
				return -1
			}
			return 1
		}
		if a.ClientUpdatedAt != b.ClientUpdatedAt {
			if a.ClientUpdatedAt < b.ClientUpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.PartID, b.PartID)
	})
	return batch
}

func (b *Buffer) finishBatch(s *shard, batch []api.ProgressSyncInput, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range batch {
		k := progressKey{accountID: item.AccountID, videoUUID: item.VideoUUID, partID: item.PartID}
		if err != nil && !s.closed {
			// Re-queue failed item unless a strictly newer write already superseded it in pending.
			if existing, ok := s.pending[k]; !ok || isNewerPing(item, existing) {
				s.pending[k] = item
			}
		}
		delete(s.inFlight, k)
	}
}

func isNewerPing(candidate, existing api.ProgressSyncInput) bool {
	if candidate.ClientUpdatedAt != existing.ClientUpdatedAt {
		return candidate.ClientUpdatedAt > existing.ClientUpdatedAt
	}
	return candidate.UpdatedAt >= existing.UpdatedAt
}

func (b *Buffer) shardFor(k progressKey) *shard {
	vk := videoShardKey{accountID: k.accountID, videoUUID: k.videoUUID}
	return b.shards[maphash.Comparable(b.seed, vk)%uint64(len(b.shards))]
}

func pingToPart(in api.ProgressSyncInput) api.PartProgress {
	return api.PartProgress{
		PartID:          in.PartID,
		PositionSeconds: in.PositionSeconds,
		DurationSeconds: in.DurationSeconds,
		Completed:       in.Completed,
		DeviceID:        in.DeviceID,
		ClientUpdatedAt: in.ClientUpdatedAt,
		UpdatedAt:       in.UpdatedAt,
	}
}

// SyncProgress coalesces an idempotent float-second progress ping and enforces monotonic clientUpdatedAt ordering.
// Returns (effectivePartState, accepted, error). accepted is false when a strictly newer timestamp already won.
func (b *Buffer) SyncProgress(ctx context.Context, in api.ProgressSyncInput) (api.PartProgress, bool, error) {
	if err := ctx.Err(); err != nil {
		return api.PartProgress{}, false, err
	}
	in.AccountID = strings.Clone(in.AccountID)
	in.VideoUUID = strings.Clone(in.VideoUUID)
	in.PartID = strings.Clone(in.PartID)
	in.DeviceID = strings.Clone(in.DeviceID)
	k := progressKey{accountID: in.AccountID, videoUUID: in.VideoUUID, partID: in.PartID}
	s := b.shardFor(k)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return api.PartProgress{}, false, ErrClosed
	}
	if !s.active {
		// Unstarted buffer (e.g. direct unit test without host lifecycle) writes synchronously.
		s.mu.Unlock()
		if err := b.storage.UpsertProgressBatch(ctx, []api.ProgressSyncInput{in}); err != nil {
			return api.PartProgress{}, false, err
		}
		return pingToPart(in), true, nil
	}

	if existing, ok := s.pending[k]; ok && !isNewerPing(in, existing) {
		s.mu.Unlock()
		return pingToPart(existing), false, nil
	}
	if inflight, ok := s.inFlight[k]; ok && !isNewerPing(in, inflight) {
		s.mu.Unlock()
		return pingToPart(inflight), false, nil
	}

	if _, exists := s.pending[k]; !exists && len(s.pending) >= maxPendingPerShard {
		// Apply bounded-memory backpressure by persisting synchronously instead of growing unboundedly.
		s.mu.Unlock()
		if err := b.storage.UpsertProgressBatch(ctx, []api.ProgressSyncInput{in}); err != nil {
			return api.PartProgress{}, false, err
		}
		return pingToPart(in), true, nil
	}

	s.pending[k] = in
	select {
	case s.dirty <- struct{}{}:
	default:
	}
	s.mu.Unlock()
	b.recordTelemetry(ctx, "coalesce", "ok")
	return pingToPart(in), true, nil
}

// GetProgress reads durable storage and overlays any unflushed/in-flight coalesced updates for read-your-own-writes consistency.
func (b *Buffer) GetProgress(ctx context.Context, accountID, videoUUID string) (api.PlaybackProgress, bool, error) {
	doc, found, err := b.storage.GetProgress(ctx, accountID, videoUUID)
	if err != nil {
		return api.PlaybackProgress{}, false, err
	}
	overlay := b.snapshotForVideo(accountID, videoUUID)
	if len(overlay) == 0 {
		return doc, found, nil
	}
	if !found {
		doc = api.PlaybackProgress{
			AccountID: accountID,
			VideoUUID: videoUUID,
			Parts:     make(map[string]api.PartProgress, len(overlay)),
		}
		found = true
	} else if doc.Parts == nil {
		doc.Parts = make(map[string]api.PartProgress, len(overlay))
	} else {
		doc.Parts = maps.Clone(doc.Parts)
	}

	for _, p := range overlay {
		if p.UID != 0 {
			doc.UID = p.UID
		}
		if p.VideoID > 0 {
			doc.VideoID = p.VideoID
		}
		existing, hasPart := doc.Parts[p.PartID]
		if !hasPart || p.ClientUpdatedAt > existing.ClientUpdatedAt || (p.ClientUpdatedAt == existing.ClientUpdatedAt && p.UpdatedAt >= existing.UpdatedAt) {
			doc.Parts[p.PartID] = pingToPart(p)
			if p.UpdatedAt >= doc.UpdatedAt {
				doc.UpdatedAt = p.UpdatedAt
				doc.LastPartID = p.PartID
			}
		}
	}
	return doc, found, nil
}

// ListProgress merges durable progress rows with any unflushed updates for accountID, sorted newest first.
func (b *Buffer) ListProgress(ctx context.Context, accountID string, page, pageSize int) ([]api.PlaybackProgress, int64, error) {
	overlay := b.snapshotForAccount(accountID)
	if len(overlay) == 0 {
		return b.storage.ListProgress(ctx, accountID, page, pageSize)
	}
	// When unflushed updates exist for this account, overlay them onto the queried page cleanly.
	rows, total, err := b.storage.ListProgress(ctx, accountID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	byVideo := make(map[string]int, len(rows))
	merged := make([]api.PlaybackProgress, len(rows))
	for i, r := range rows {
		r.Parts = maps.Clone(r.Parts)
		if r.Parts == nil {
			r.Parts = map[string]api.PartProgress{}
		}
		merged[i] = r
		byVideo[r.VideoUUID] = i
	}
	addedNew := int64(0)
	for _, p := range overlay {
		idx, ok := byVideo[p.VideoUUID]
		if !ok {
			if page == 1 {
				doc := api.PlaybackProgress{
					AccountID:  p.AccountID,
					UID:        p.UID,
					VideoUUID:  p.VideoUUID,
					VideoID:    p.VideoID,
					LastPartID: p.PartID,
					Parts:      map[string]api.PartProgress{p.PartID: pingToPart(p)},
					UpdatedAt:  p.UpdatedAt,
				}
				byVideo[p.VideoUUID] = len(merged)
				merged = append(merged, doc)
			}
			addedNew++
			continue
		}
		doc := &merged[idx]
		existing, hasPart := doc.Parts[p.PartID]
		if !hasPart || p.ClientUpdatedAt > existing.ClientUpdatedAt || (p.ClientUpdatedAt == existing.ClientUpdatedAt && p.UpdatedAt >= existing.UpdatedAt) {
			doc.Parts[p.PartID] = pingToPart(p)
			if p.UpdatedAt >= doc.UpdatedAt {
				doc.UpdatedAt = p.UpdatedAt
				doc.LastPartID = p.PartID
			}
		}
	}
	slices.SortFunc(merged, func(a, b api.PlaybackProgress) int {
		if a.UpdatedAt != b.UpdatedAt {
			if a.UpdatedAt > b.UpdatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.VideoUUID, b.VideoUUID)
	})
	if len(merged) > pageSize {
		merged = merged[:pageSize]
	}
	return merged, total + addedNew, nil
}

func (b *Buffer) snapshotForVideo(accountID, videoUUID string) []api.ProgressSyncInput {
	var out []api.ProgressSyncInput
	for _, s := range b.shards {
		s.mu.Lock()
		for k, v := range s.inFlight {
			if k.accountID == accountID && k.videoUUID == videoUUID {
				out = append(out, v)
			}
		}
		for k, v := range s.pending {
			if k.accountID == accountID && k.videoUUID == videoUUID {
				out = append(out, v)
			}
		}
		s.mu.Unlock()
	}
	return out
}

func (b *Buffer) snapshotForAccount(accountID string) []api.ProgressSyncInput {
	var out []api.ProgressSyncInput
	for _, s := range b.shards {
		s.mu.Lock()
		for k, v := range s.inFlight {
			if k.accountID == accountID {
				out = append(out, v)
			}
		}
		for k, v := range s.pending {
			if k.accountID == accountID {
				out = append(out, v)
			}
		}
		s.mu.Unlock()
	}
	return out
}

func (b *Buffer) recordTelemetry(ctx context.Context, op, outcome string) {
	if b.observer == nil {
		return
	}
	defer func() { _ = recover() }()
	b.observer.Record(ctx, telemetry.Sample{Signal: "progress.sync", Operation: op, Outcome: outcome})
}
