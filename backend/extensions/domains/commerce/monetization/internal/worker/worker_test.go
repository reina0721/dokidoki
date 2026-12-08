package worker

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type stubWorkerStore struct {
	api.Store
	sweptAt         int64
	settledPeriod   string
	settledBy       string
	settledAt       int64
}

func (s *stubWorkerStore) SweepExpiringSponsorships(_ context.Context, now int64) (api.SponsorshipSweepSummary, error) {
	s.sweptAt = now
	return api.SponsorshipSweepSummary{AutoRenewed: 2, MovedToGrace: 1, Expired: 1}, nil
}

func (s *stubWorkerStore) RunIncentiveSettlement(_ context.Context, periodKey, triggeredBy string, now int64) (api.IncentiveRun, error) {
	s.settledPeriod = periodKey
	s.settledBy = triggeredBy
	s.settledAt = now
	return api.IncentiveRun{PeriodKey: periodKey, DistributedCents: 100000, EligibleWorkCount: 3, SettledCreatorCount: 2}, nil
}

func TestWorkerHandlersAndSchedules(t *testing.T) {
	now := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	st := &stubWorkerStore{}
	w := MonetizationWorker{Store: st, Clock: fixedClock{t: now}}

	sweepSpec := w.SponsorshipSweepHandlerSpec()
	if sweepSpec.ID != api.JobKindSponsorshipSweep || sweepSpec.Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected sweep spec: %+v", sweepSpec)
	}
	if err := sweepSpec.Handle(t.Context(), jobs.JobContext{JobID: "j1"}); err != nil {
		t.Fatalf("sweep handle failed: %v", err)
	}
	if st.sweptAt != now.UnixMilli() {
		t.Fatalf("expected sweptAt=%d, got %d", now.UnixMilli(), st.sweptAt)
	}

	incSpec := w.IncentiveSettlementHandlerSpec()
	if incSpec.ID != api.JobKindIncentiveSettlement || incSpec.Queue != jobs.QueueHeavy {
		t.Fatalf("unexpected incentive spec: %+v", incSpec)
	}
	// Empty payload defaults to previous UTC month ("2026-11").
	if err := incSpec.Handle(t.Context(), jobs.JobContext{JobID: "j2"}); err != nil {
		t.Fatalf("incentive handle failed: %v", err)
	}
	if st.settledPeriod != "2026-11" || st.settledBy != "scheduler" {
		t.Fatalf("expected default period=2026-11 scheduler, got period=%q by=%q", st.settledPeriod, st.settledBy)
	}
	// Explicit payload overrides periodKey.
	if err := incSpec.Handle(t.Context(), jobs.JobContext{JobID: "j3", Payload: []byte(`{"periodKey":"2026-10","triggeredBy":"ops"}`)}); err != nil {
		t.Fatalf("incentive override handle failed: %v", err)
	}
	if st.settledPeriod != "2026-10" || st.settledBy != "ops" {
		t.Fatalf("expected override period=2026-10 ops, got period=%q by=%q", st.settledPeriod, st.settledBy)
	}

	sSched := SponsorshipSweepScheduleSpec()
	iSched := IncentiveSettlementScheduleSpec()
	if sSched.ID != api.ScheduleIDSponsorshipSweep || iSched.ID != api.ScheduleIDIncentiveSettlement {
		t.Fatalf("unexpected schedule specs: %+v %+v", sSched, iSched)
	}
}
