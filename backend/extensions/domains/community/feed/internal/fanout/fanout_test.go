package fanout

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

var _ clock.Source = fixedClock{}

type stubCfg struct{ raw []byte }

func (s stubCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "feed" {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

type fakeEnqueuer struct {
	reqs []jobs.Request
}

func (f *fakeEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.reqs = append(f.reqs, req)
	return "job-1", nil
}
func (f *fakeEnqueuer) CancelByDedupe(context.Context, string) error              { return nil }
func (f *fakeEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) { return jobs.Record{}, false, nil }

type memInboxStore struct {
	api.Store
	batches [][]string
	items   map[string]content.FeedItem
	expAt   int64
}

func (m *memInboxStore) BatchInsertInbox(_ context.Context, item content.FeedItem, recipients []string, expiresAt int64) (int, error) {
	if m.items == nil {
		m.items = map[string]content.FeedItem{}
	}
	m.batches = append(m.batches, append([]string(nil), recipients...))
	m.expAt = expiresAt
	inserted := 0
	for _, r := range recipients {
		k := r + ":" + item.Kind + ":" + item.ID
		if _, dup := m.items[k]; !dup {
			m.items[k] = item
			inserted++
		}
	}
	return inserted, nil
}

func TestHybridPushPullCutoffAndAsyncWorker(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	cfg := stubCfg{raw: []byte(`{"celebrityFollowerThreshold":100,"fanoutBatchSize":2,"inboxRetentionDays":15}`)}
	enq := &fakeEnqueuer{}
	st := &memInboxStore{}

	svc := &Service{
		Store:      st,
		Jobs:       enq,
		RuntimeCfg: cfg,
		Clock:      fixedClock{t: now},
	}

	item := content.FeedItem{
		Kind:            "articles",
		ID:              "art-42",
		Title:           "Hybrid Fanout",
		AuthorAccountID: "creator-1",
		AuthorUID:       7,
		CreatedAt:       now.UnixMilli(),
	}

	// 1. Celebrity cutoff: totalFollowers >= threshold (100) MUST skip write-fanout!
	out, err := svc.PublishToFollowers(context.Background(), item, []string{"f1", "f2"}, 100)
	if err != nil {
		t.Fatalf("celebrity publish failed: %v", err)
	}
	if out.Mode != api.ModePullCelebrity || out.EnqueuedBatches != 0 || len(enq.reqs) != 0 || len(st.items) != 0 {
		t.Fatalf("expected pull_celebrity bypass with zero writes, got out=%+v reqs=%d items=%d", out, len(enq.reqs), len(st.items))
	}

	// 2. Normal creator: totalFollowers < threshold (99) chunks 5 unique followers into 3 batches (2+2+1) of feed.fanout-write jobs!
	out, err = svc.PublishToFollowers(context.Background(), item, []string{"f1", "f2", "f2", "f3", "f4", "f5", ""}, 99)
	if err != nil {
		t.Fatalf("push enqueue failed: %v", err)
	}
	if out.Mode != api.ModePushEnqueued || out.EnqueuedBatches != 3 || len(enq.reqs) != 3 {
		t.Fatalf("expected 3 enqueued batches, got out=%+v reqs=%d", out, len(enq.reqs))
	}
	for i, req := range enq.reqs {
		if req.Kind != api.JobKindFanoutWrite || req.Queue != jobs.QueueGeneral {
			t.Fatalf("batch %d unexpected job kind/queue: %+v", i, req)
		}
	}

	// 3. Execute feed.fanout-write worker handler over all 3 enqueued payloads -> inserts all 5 unique recipients idempotently!
	spec := WorkerHandler(st, cfg, fixedClock{t: now})
	if spec.ID != api.JobKindFanoutWrite || spec.Kind != api.JobKindFanoutWrite {
		t.Fatalf("unexpected worker spec: %+v", spec)
	}
	heartbeats := 0
	for _, req := range enq.reqs {
		if err := spec.Handle(context.Background(), jobs.JobContext{
			JobID:   "job-exec",
			Queue:   req.Queue,
			Kind:    req.Kind,
			Payload: req.Payload,
			Heartbeat: func(context.Context, int, string) error {
				heartbeats++
				return nil
			},
		}); err != nil {
			t.Fatalf("worker handle failed: %v", err)
		}
	}
	if len(st.items) != 5 || heartbeats != 3 {
		t.Fatalf("expected 5 inbox items and 3 heartbeats, got items=%d heartbeats=%d", len(st.items), heartbeats)
	}
	wantExp := now.Add(15 * 24 * time.Hour).UnixMilli()
	if st.expAt != wantExp {
		t.Fatalf("expected expiresAt=%d (15d retention), got %d", wantExp, st.expAt)
	}

	// 4. Direct fallback (Jobs == nil) batch-inserts straight into feed-inbox.
	directStore := &memInboxStore{}
	directSvc := &Service{
		Store:      directStore,
		RuntimeCfg: cfg,
		Clock:      fixedClock{t: now},
	}
	out, err = directSvc.PublishToFollowers(context.Background(), item, []string{"u1", "u2", "u3"}, 3)
	if err != nil {
		t.Fatalf("direct fanout failed: %v", err)
	}
	if out.Mode != api.ModePushDirect || out.InsertedCount != 3 || len(directStore.batches) != 2 {
		t.Fatalf("expected direct insert of 3 in 2 batches, got out=%+v batches=%d", out, len(directStore.batches))
	}
}
