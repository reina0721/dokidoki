package worker

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

type stubService struct {
	sweeps int
}

func (s *stubService) Sweep(_ context.Context, heartbeat func(context.Context, int, string) error) (api.SweepSummary, error) {
	s.sweeps++
	if heartbeat != nil {
		_ = heartbeat(context.Background(), 100, "completed")
	}
	return api.SweepSummary{EventsScanned: 10}, nil
}

func (*stubService) RollbackIncident(context.Context, string, string, string) (api.RollbackOutcome, error) {
	return api.RollbackOutcome{}, nil
}

func (*stubService) DismissIncident(context.Context, string, string, string) (api.Incident, error) {
	return api.Incident{}, nil
}

func TestWorkerSpecsAndExecution(t *testing.T) {
	svc := &stubService{}
	w := AntifraudWorker{Service: svc}

	hs := w.HandlerSpec()
	if hs.ID != AntifraudHandlerID || hs.Queue != jobs.QueueHeavy || hs.Kind != AntifraudJobKind {
		t.Fatalf("unexpected handler spec: %+v", hs)
	}
	ss := ScheduleSpec()
	if ss.ID != AntifraudScheduleID || ss.Queue != jobs.QueueHeavy || ss.Kind != AntifraudJobKind || ss.CronExpr != "*/30 * * * *" {
		t.Fatalf("unexpected schedule spec: %+v", ss)
	}

	if err := hs.Handle(context.Background(), jobs.JobContext{JobID: "job-1", Queue: jobs.QueueHeavy, Kind: AntifraudJobKind}); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if svc.sweeps != 1 {
		t.Fatalf("expected 1 sweep execution, got %d", svc.sweeps)
	}
}
