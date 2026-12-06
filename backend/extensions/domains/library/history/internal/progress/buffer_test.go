package progress_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/progress"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type memBackingStore struct {
	mu          sync.Mutex
	docs        map[string]api.PlaybackProgress
	batchCalls  atomic.Int64
	itemsStored atomic.Int64
	closed      atomic.Bool
}

func newMemBackingStore() *memBackingStore {
	return &memBackingStore{docs: map[string]api.PlaybackProgress{}}
}

func (m *memBackingStore) UpsertProgressBatch(_ context.Context, items []api.ProgressSyncInput) error {
	if m.closed.Load() {
		return errors.New("storage closed before drain completed")
	}
	m.batchCalls.Add(1)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, in := range items {
		m.itemsStored.Add(1)
		key := in.AccountID + "|" + in.VideoUUID
		doc, ok := m.docs[key]
		if !ok {
			doc = api.PlaybackProgress{
				AccountID: in.AccountID,
				UID:       in.UID,
				VideoUUID: in.VideoUUID,
				VideoID:   in.VideoID,
				Parts:     map[string]api.PartProgress{},
			}
		}
		existing, hasPart := doc.Parts[in.PartID]
		if !hasPart || in.ClientUpdatedAt >= existing.ClientUpdatedAt {
			doc.Parts[in.PartID] = api.PartProgress{
				PartID:          in.PartID,
				PositionSeconds: in.PositionSeconds,
				DurationSeconds: in.DurationSeconds,
				Completed:       in.Completed,
				DeviceID:        in.DeviceID,
				ClientUpdatedAt: in.ClientUpdatedAt,
				UpdatedAt:       in.UpdatedAt,
			}
			doc.LastPartID = in.PartID
			if in.UpdatedAt >= doc.UpdatedAt {
				doc.UpdatedAt = in.UpdatedAt
			}
		}
		m.docs[key] = doc
	}
	return nil
}

func (m *memBackingStore) GetProgress(_ context.Context, accountID, videoUUID string) (api.PlaybackProgress, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	doc, ok := m.docs[accountID+"|"+videoUUID]
	return doc, ok, nil
}

func (m *memBackingStore) ListProgress(_ context.Context, accountID string, _, _ int) ([]api.PlaybackProgress, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.PlaybackProgress
	for _, doc := range m.docs {
		if doc.AccountID == accountID {
			out = append(out, doc)
		}
	}
	return out, int64(len(out)), nil
}

func TestBufferConcurrentCoalescingStaleTimestampAndQuiesceDrain(t *testing.T) {
	storage := newMemBackingStore()
	// Long flush interval guarantees writes remain buffered until Quiesce drains them!
	buf := progress.NewWithOptions(storage, nil, progress.Options{FlushInterval: 10 * time.Second})

	app, err := host.New(host.Plan{
		Units: []host.Unit{
			{
				ID: "database",
				Init: func(_ context.Context, res host.ResourceScope, _ host.TaskScope) error {
					return res.Defer("close-db", func(context.Context) error {
						storage.closed.Store(true)
						return nil
					})
				},
			},
			buf.Unit("domains.history.progress"),
		},
		Edges: []host.Edge{{From: "domains.history.progress", To: "database", Reason: "requires database"}},
	}, host.Options{ShutdownTimeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	// 1. Blast 100 concurrent pings with varying clientUpdatedAt for the same (account, video, part).
	const workers = 100
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		ts := int64(1000 + i)
		pos := float64(i) + 0.25
		go func(clientTS int64, position float64) {
			defer wg.Done()
			_, _, syncErr := buf.SyncProgress(t.Context(), api.ProgressSyncInput{
				AccountID:       "acct-1",
				UID:             1,
				VideoUUID:       "vid-1",
				VideoID:         101,
				PartID:          "1",
				PositionSeconds: position,
				DurationSeconds: 600,
				DeviceID:        "dev-a",
				ClientUpdatedAt: clientTS,
				UpdatedAt:       clientTS,
			})
			if syncErr != nil {
				t.Errorf("SyncProgress failed: %v", syncErr)
			}
		}(ts, pos)
	}
	wg.Wait()

	// 2. Stale out-of-order ping from older device MUST NOT overwrite the latest timestamp (1099).
	part, accepted, err := buf.SyncProgress(t.Context(), api.ProgressSyncInput{
		AccountID:       "acct-1",
		UID:             1,
		VideoUUID:       "vid-1",
		VideoID:         101,
		PartID:          "1",
		PositionSeconds: 5.5,
		DurationSeconds: 600,
		DeviceID:        "dev-stale",
		ClientUpdatedAt: 1050,
		UpdatedAt:       2000,
	})
	if err != nil {
		t.Fatalf("stale SyncProgress err: %v", err)
	}
	if accepted {
		t.Fatal("expected stale clientUpdatedAt ping to be rejected (accepted=false)")
	}
	if part.ClientUpdatedAt != 1099 || part.PositionSeconds != 99.25 {
		t.Fatalf("stale ping clobbered state: %+v", part)
	}

	// 3. Read-your-own-writes sees coalesced state immediately BEFORE flush!
	live, found, err := buf.GetProgress(t.Context(), "acct-1", "vid-1")
	if err != nil || !found || live.Parts["1"].PositionSeconds != 99.25 {
		t.Fatalf("GetProgress read-your-own-writes failed: found=%v err=%v doc=%+v", found, err, live)
	}
	if storage.batchCalls.Load() != 0 {
		t.Fatalf("expected 0 DB writes before flush/Quiesce, got %d", storage.batchCalls.Load())
	}

	// 4. Stop(Quiesce) drains all buffered writes BEFORE database closes!
	if err := app.Stop(context.Background()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if !storage.closed.Load() {
		t.Fatal("expected database to close after progress buffer drained")
	}
	if storage.batchCalls.Load() != 1 || storage.itemsStored.Load() != 1 {
		t.Fatalf("expected 100 concurrent pings coalesced into 1 DB batch of 1 item, got batches=%d items=%d",
			storage.batchCalls.Load(), storage.itemsStored.Load())
	}
	persisted, ok, _ := storage.GetProgress(t.Context(), "acct-1", "vid-1")
	if !ok || persisted.Parts["1"].ClientUpdatedAt != 1099 || persisted.Parts["1"].PositionSeconds != 99.25 {
		t.Fatalf("persisted state after Quiesce mismatch: ok=%v doc=%+v", ok, persisted)
	}

	// 5. Admission closed after Quiesce rejects new writes cleanly with ErrClosed.
	if _, _, err := buf.SyncProgress(t.Context(), api.ProgressSyncInput{
		AccountID: "acct-1", VideoUUID: "vid-1", PartID: "1", ClientUpdatedAt: 2000, UpdatedAt: 2000,
	}); !errors.Is(err, progress.ErrClosed) {
		t.Fatalf("expected ErrClosed after Quiesce, got %v", err)
	}
}
