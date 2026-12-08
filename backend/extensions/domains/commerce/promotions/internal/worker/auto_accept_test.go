package worker

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

type stubStore struct {
	api.Store
	calledNow int64
	calledLim int
	summary   api.AutoAcceptSummary
	err       error
}

func (s *stubStore) AutoAcceptOverdueDeals(_ context.Context, now int64, limit int) (api.AutoAcceptSummary, error) {
	s.calledNow = now
	s.calledLim = limit
	return s.summary, s.err
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type stubCfg struct{ raw []byte }

func (c stubCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	if len(c.raw) == 0 {
		return nil, 0, false, nil
	}
	return c.raw, 1, true, nil
}

func TestAutoAcceptWorkerSpecsAndExecution(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	st := &stubStore{summary: api.AutoAcceptSummary{Scanned: 3, Accepted: 2, Failed: 1}}
	w := AutoAcceptWorker{Store: st, Clock: fixedClock{t: now}}

	hSpec := w.HandlerSpec()
	if hSpec.ID != HandlerID || hSpec.Queue != jobs.QueueHeavy || hSpec.Kind != JobKind || hSpec.Handle == nil {
		t.Fatalf("unexpected handler spec: %+v", hSpec)
	}
	sSpec := ScheduleSpec()
	if sSpec.ID != ScheduleID || sSpec.Queue != jobs.QueueHeavy || sSpec.Kind != JobKind || sSpec.CronExpr == "" {
		t.Fatalf("unexpected schedule spec: %+v", sSpec)
	}

	if err := hSpec.Handle(context.Background(), jobs.JobContext{JobID: "j1", Queue: jobs.QueueHeavy, Kind: JobKind}); err != nil {
		t.Fatalf("Handle failed: %v", err)
	}
	if st.calledNow != now.UnixMilli() || st.calledLim != defaultBatch {
		t.Fatalf("unexpected sweep call args: now=%d limit=%d", st.calledNow, st.calledLim)
	}

	// Disabled runtimecfg skips sweep cleanly.
	st2 := &stubStore{}
	wDisabled := AutoAcceptWorker{Store: st2, Clock: fixedClock{t: now}, RuntimeCfg: stubCfg{raw: []byte(`{"enabled":false}`)}}
	sum, err := wDisabled.Run(context.Background(), nil)
	if err != nil || sum.Scanned != 0 || st2.calledNow != 0 {
		t.Fatalf("expected disabled worker to skip sweep, got sum=%+v err=%v calledNow=%d", sum, err, st2.calledNow)
	}
}
