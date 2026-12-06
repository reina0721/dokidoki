package worker_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/indexing"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/worker"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

type fakeWorkerStore struct {
	api.Store
	docs     map[string]api.SearchDocument
	events   []api.HotEvent
	board    []api.HotTerm
	replaced []api.HotTerm
}

func (f *fakeWorkerStore) UpsertDocument(_ context.Context, d api.SearchDocument) error {
	if f.docs == nil {
		f.docs = map[string]api.SearchDocument{}
	}
	f.docs[d.DocKey] = d
	return nil
}
func (f *fakeWorkerStore) ListHotEventsSince(context.Context, int64, int) ([]api.HotEvent, error) {
	return f.events, nil
}
func (f *fakeWorkerStore) ListHotBoard(context.Context, bool, int) ([]api.HotTerm, error) {
	return f.board, nil
}
func (f *fakeWorkerStore) ReplaceComputedHotBoard(_ context.Context, computed []api.HotTerm, _ int64) error {
	f.replaced = computed
	f.board = computed
	return nil
}

func TestIndexWorkerAndHotBoardWorker(t *testing.T) {
	now := time.Date(2026, 6, 1, 14, 0, 0, 0, time.UTC)
	clk := fixedClock{t: now}
	st := &fakeWorkerStore{
		events: []api.HotEvent{
			{BucketHour: hotboard.TruncateHourUTC(now.UnixMilli()), Query: "DokiDoki", NormalizedQuery: "dokidoki", ActorKey: "acct:1", CreatedAt: now.UnixMilli()},
			{BucketHour: hotboard.TruncateHourUTC(now.UnixMilli()), Query: "DokiDoki", NormalizedQuery: "dokidoki", ActorKey: "acct:2", CreatedAt: now.UnixMilli()},
			{BucketHour: hotboard.TruncateHourUTC(now.UnixMilli()), Query: "DokiDoki", NormalizedQuery: "dokidoki", ActorKey: "acct:2", CreatedAt: now.UnixMilli()},
		},
	}

	svc := &indexing.Service{Store: st, Clock: clk}
	idxWorker := worker.IndexWorker{Processor: svc}
	spec := idxWorker.HandlerSpec()
	if spec.Kind != api.JobKindIndexDocument || spec.Queue != jobs.QueueGeneral {
		t.Fatalf("unexpected index worker spec: %+v", spec)
	}
	raw, _ := json.Marshal(indexing.JobPayload{
		Action: indexing.ActionUpsert,
		Document: search.Document{
			ID:    "doc-1",
			Kind:  api.KindArticle,
			Title: "Test Article",
		},
	})
	if err := spec.Handle(context.Background(), jobs.JobContext{JobID: "j1", Payload: raw}); err != nil {
		t.Fatalf("IndexWorker handle: %v", err)
	}
	if _, ok := st.docs["article:doc-1"]; !ok {
		t.Fatalf("expected article:doc-1 indexed by worker")
	}

	hotW := worker.HotBoardWorker{Store: st, Clock: clk}
	hSpec := hotW.HandlerSpec()
	sSpec := worker.HotBoardScheduleSpec()
	if hSpec.Queue != jobs.QueueHeavy || sSpec.CronExpr != "*/10 * * * *" {
		t.Fatalf("unexpected hot worker specs: handler=%+v schedule=%+v", hSpec, sSpec)
	}
	summary, err := hotW.Run(context.Background(), nil)
	if err != nil {
		t.Fatalf("HotBoardWorker.Run: %v", err)
	}
	if summary.EventsScanned != 3 || summary.TermsComputed != 1 || st.replaced[0].UniqueActors != 2 {
		t.Fatalf("unexpected hot board worker outcome: summary=%+v replaced=%+v", summary, st.replaced)
	}
	_ = clock.Now(clk)
}
