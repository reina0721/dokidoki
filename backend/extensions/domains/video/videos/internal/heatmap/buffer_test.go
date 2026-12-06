package heatmap

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type fakeHeatmapStorage struct {
	mu      sync.Mutex
	failN   int
	flushes int
	data    map[Key]RecordData
}

func (f *fakeHeatmapStorage) FlushHeatmap(_ context.Context, deltas map[Key][BucketCount]int64, now int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failN > 0 {
		f.failN--
		return errors.New("transient write failure")
	}
	f.flushes++
	if f.data == nil {
		f.data = make(map[Key]RecordData)
	}
	for k, arr := range deltas {
		rec := f.data[k]
		for i := 0; i < BucketCount; i++ {
			rec.Buckets[i] += arr[i]
			rec.TotalSamples += arr[i]
		}
		rec.UpdatedAt = now
		f.data[k] = rec
	}
	return nil
}

func (f *fakeHeatmapStorage) GetHeatmap(_ context.Context, videoUUID string, partID int) (RecordData, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.data[Key{VideoUUID: videoUUID, PartID: partID}], nil
}

func TestNormalizeCurveAndPeakBuckets(t *testing.T) {
	var empty [BucketCount]int64
	curve, peaks := NormalizeCurve(empty)
	if len(curve) != BucketCount || len(peaks) != 0 {
		t.Fatalf("empty curve mismatch: len=%d peaks=%v", len(curve), peaks)
	}

	var b [BucketCount]int64
	b[10] = 100
	b[30] = 80
	b[50] = 90
	b[70] = 40 // below 0.75 threshold
	b[90] = 75
	curve, peaks = NormalizeCurve(b)
	if curve[10] != 1.0 || curve[30] != 0.8 || curve[70] != 0.4 {
		t.Fatalf("unexpected curve values: [10]=%v [30]=%v [70]=%v", curve[10], curve[30], curve[70])
	}
	wantPeaks := []int{10, 50, 30, 90}
	if len(peaks) != len(wantPeaks) {
		t.Fatalf("peaks=%v want=%v", peaks, wantPeaks)
	}
	for i := range wantPeaks {
		if peaks[i] != wantPeaks[i] {
			t.Fatalf("peaks[%d]=%d want=%d", i, peaks[i], wantPeaks[i])
		}
	}
}

type testTaskScope struct {
	wg  sync.WaitGroup
	ctx context.Context
}

func (s *testTaskScope) Go(_ string, _ bool, fn func(context.Context) error) error {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		_ = fn(s.ctx) // Background worker exits cleanly on context/stopCh cancellation.
	}()
	return nil
}

func TestHeatmapBufferCoalesceRetryAndQuiesceDrain(t *testing.T) {
	st := &fakeHeatmapStorage{failN: 1}
	buf := New(st, nil, nil, Settings{FlushInterval: 10 * time.Second, BatchTrigger: 100})

	// Record events and verify live overlay before flush.
	n := buf.Record("vid-1", 1, []Event{
		{Bucket: 25, Kind: "replay"},
		{Bucket: 25, Kind: "seek"},
		{Bucket: 80, Kind: "replay"},
		{Bucket: 120, Kind: "replay"}, // invalid bucket ignored
	})
	if n != 3 {
		t.Fatalf("accepted=%d want 3", n)
	}
	snap, err := buf.Get(context.Background(), "vid-1", 1)
	if err != nil || snap.TotalSamples != 3 || snap.Curve[25] != 1.0 || snap.Curve[80] != 0.5 {
		t.Fatalf("unexpected pre-flush snapshot: %+v err=%v", snap, err)
	}

	// First flush fails transiently and restores deltas into pending.
	if err := buf.FlushOnce(context.Background()); err == nil {
		t.Fatal("expected first flush failure")
	}

	// Start via host.Unit, then Quiesce must drain pending deltas to storage and seal future writes.
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scope := &testTaskScope{ctx: runCtx}
	unit := buf.Unit("domains.videos.heatmap")
	if err := unit.Start(context.Background(), host.ResourceScope(nil), scope); err != nil {
		t.Fatalf("unit start failed: %v", err)
	}
	if err := unit.Quiesce(context.Background()); err != nil {
		t.Fatalf("unit quiesce failed: %v", err)
	}
	scope.wg.Wait()

	// Sealed buffer ignores post-quiesce writes.
	if got := buf.Record("vid-1", 1, []Event{{Bucket: 1, Kind: "seek"}}); got != 0 {
		t.Fatalf("sealed buffer accepted %d events", got)
	}
	rec, _ := st.GetHeatmap(context.Background(), "vid-1", 1)
	if rec.TotalSamples != 3 || rec.Buckets[25] != 2 || rec.Buckets[80] != 1 {
		t.Fatalf("quiesce did not flush pending deltas: %+v", rec)
	}
}
