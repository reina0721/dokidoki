// Package heatmap implements coalesced in-memory bucketing for replay/seek events,
// bounded hotcache reads, normalized high-energy curve computation, and quiescent shutdown drain.
package heatmap

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

const (
	BucketCount          = 100
	CacheNamespaceName   = "videos-heatmap"
	DefaultCacheTTL      = 15 * time.Second
	DefaultCacheMaxItems = 4096
	DefaultFlushInterval = 3 * time.Second
	DefaultBatchTrigger  = 32
	MaxEventsPerCall     = 50
	maxPendingKeys       = 20_000
	flushTimeout         = 8 * time.Second
	maxPeakCount         = 5
	peakThreshold        = 0.75
)

type Key struct {
	VideoUUID string
	PartID    int
}

type Event = api.HeatmapEvent

type RecordData struct {
	Buckets      [BucketCount]int64
	TotalSamples int64
	UpdatedAt    int64
}

type Snapshot = api.HeatmapSnapshot

type Settings struct {
	FlushInterval time.Duration
	BatchTrigger  int
	CacheTTL      time.Duration
}

type Storage interface {
	FlushHeatmap(ctx context.Context, deltas map[Key][BucketCount]int64, now int64) error
	GetHeatmap(ctx context.Context, videoUUID string, partID int) (RecordData, error)
}

type Buffer struct {
	storage       Storage
	clock         clock.Source
	cache         hotcache.Namespace
	flushInterval time.Duration
	batchTrigger  int

	sealed atomic.Bool

	mu      sync.Mutex
	pending map[Key]*[BucketCount]int64
	started bool

	wakeCh    chan struct{}
	stopCh    chan struct{}
	doneCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
}

func New(storage Storage, clk clock.Source, cache hotcache.Namespace, cfg Settings) *Buffer {
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = DefaultFlushInterval
	}
	if cfg.BatchTrigger <= 0 {
		cfg.BatchTrigger = DefaultBatchTrigger
	}
	return &Buffer{
		storage:       storage,
		clock:         clk,
		cache:         cache,
		flushInterval: cfg.FlushInterval,
		batchTrigger:  cfg.BatchTrigger,
		pending:       make(map[Key]*[BucketCount]int64),
		wakeCh:        make(chan struct{}, 1),
		stopCh:        make(chan struct{}),
		doneCh:        make(chan struct{}),
	}
}

func cacheKey(videoUUID string, partID int) string {
	return strings.ToLower(videoUUID) + ":" + strconv.Itoa(partID)
}

// Record coalesces valid replay/seek bucket increments into memory without blocking on DB I/O.
func (b *Buffer) Record(videoUUID string, partID int, events []Event) int {
	if b == nil || videoUUID == "" || partID <= 0 || len(events) == 0 || b.sealed.Load() {
		return 0
	}
	key := Key{VideoUUID: strings.ToLower(videoUUID), PartID: partID}
	b.mu.Lock()
	if b.sealed.Load() {
		b.mu.Unlock()
		return 0
	}
	arr, exists := b.pending[key]
	if !exists {
		if len(b.pending) >= maxPendingKeys {
			b.mu.Unlock()
			return 0
		}
		arr = &[BucketCount]int64{}
		b.pending[key] = arr
	}
	accepted := 0
	for _, ev := range events {
		if ev.Bucket < 0 || ev.Bucket >= BucketCount {
			continue
		}
		if ev.Kind != "replay" && ev.Kind != "seek" {
			continue
		}
		arr[ev.Bucket]++
		accepted++
	}
	trigger := len(b.pending) >= b.batchTrigger
	b.mu.Unlock()

	if trigger {
		select {
		case b.wakeCh <- struct{}{}:
		default:
		}
	}
	return accepted
}

func (b *Buffer) takePending() map[Key][BucketCount]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) == 0 {
		return nil
	}
	batch := make(map[Key][BucketCount]int64, len(b.pending))
	for k, arr := range b.pending {
		if arr != nil {
			batch[k] = *arr
		}
	}
	b.pending = make(map[Key]*[BucketCount]int64)
	return batch
}

func (b *Buffer) restorePending(batch map[Key][BucketCount]int64) {
	if len(batch) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for k, deltas := range batch {
		arr, exists := b.pending[k]
		if !exists {
			if len(b.pending) >= maxPendingKeys {
				continue
			}
			arr = &[BucketCount]int64{}
			b.pending[k] = arr
		}
		for i := 0; i < BucketCount; i++ {
			arr[i] += deltas[i]
		}
	}
}

func (b *Buffer) FlushOnce(ctx context.Context) error {
	if b == nil || b.storage == nil {
		return nil
	}
	batch := b.takePending()
	if len(batch) == 0 {
		return nil
	}
	writeCtx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	if err := b.storage.FlushHeatmap(writeCtx, batch, clock.Now(b.clock).UnixMilli()); err != nil {
		b.restorePending(batch)
		return err
	}
	if b.cache != nil {
		for k := range batch {
			b.cache.Delete(cacheKey(k.VideoUUID, k.PartID))
		}
	}
	return nil
}

// Get returns the normalized 100-bucket high-energy curve and peak bucket indices.
func (b *Buffer) Get(ctx context.Context, videoUUID string, partID int) (Snapshot, error) {
	lowerUUID := strings.ToLower(videoUUID)
	var rec RecordData
	var err error
	if b.storage != nil {
		if b.cache != nil {
			rec, err = hotcache.GetOrLoad(ctx, b.cache, cacheKey(lowerUUID, partID), func(loadCtx context.Context) (RecordData, error) {
				return b.storage.GetHeatmap(loadCtx, lowerUUID, partID)
			})
		} else {
			rec, err = b.storage.GetHeatmap(ctx, lowerUUID, partID)
		}
		if err != nil {
			return Snapshot{}, err
		}
	}
	// Overlay any locally buffered deltas not yet flushed to persistent storage.
	b.mu.Lock()
	if pendingArr, ok := b.pending[Key{VideoUUID: lowerUUID, PartID: partID}]; ok && pendingArr != nil {
		for i := 0; i < BucketCount; i++ {
			if pendingArr[i] > 0 {
				rec.Buckets[i] += pendingArr[i]
				rec.TotalSamples += pendingArr[i]
			}
		}
	}
	b.mu.Unlock()

	curve, peaks := NormalizeCurve(rec.Buckets)
	bucketsSlice := make([]int64, BucketCount)
	copy(bucketsSlice, rec.Buckets[:])
	return Snapshot{
		VideoUUID:    lowerUUID,
		PartID:       partID,
		Buckets:      bucketsSlice,
		Curve:        curve,
		PeakBuckets:  peaks,
		TotalSamples: rec.TotalSamples,
		UpdatedAt:    rec.UpdatedAt,
	}, nil
}

// NormalizeCurve scales a 100-bucket raw sample histogram into [0.0..1.0] and returns
// up to 5 local high-energy peak bucket indices ordered by descending intensity.
func NormalizeCurve(buckets [BucketCount]int64) ([]float64, []int) {
	curve := make([]float64, BucketCount)
	var maxVal int64
	for _, v := range buckets {
		if v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		return curve, []int{}
	}
	type candidate struct {
		idx int
		val int64
	}
	peaks := make([]candidate, 0, maxPeakCount)
	for i := 0; i < BucketCount; i++ {
		norm := math.Round((float64(buckets[i])/float64(maxVal))*10000) / 10000
		curve[i] = norm
		if norm < peakThreshold {
			continue
		}
		leftOK := i == 0 || buckets[i] > buckets[i-1] || (buckets[i] == buckets[i-1] && (len(peaks) == 0 || peaks[len(peaks)-1].idx != i-1))
		rightOK := i == BucketCount-1 || buckets[i] >= buckets[i+1]
		if leftOK && rightOK {
			peaks = append(peaks, candidate{idx: i, val: buckets[i]})
		}
	}
	slices.SortFunc(peaks, func(a, b candidate) int {
		if a.val != b.val {
			if a.val > b.val {
				return -1
			}
			return 1
		}
		return a.idx - b.idx
	})
	if len(peaks) > maxPeakCount {
		peaks = peaks[:maxPeakCount]
	}
	outPeaks := make([]int, 0, len(peaks))
	for _, p := range peaks {
		outPeaks = append(outPeaks, p.idx)
	}
	return curve, outPeaks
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
				if err := tasks.Go("videos-heatmap-flush", true, func(runCtx context.Context) error {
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
