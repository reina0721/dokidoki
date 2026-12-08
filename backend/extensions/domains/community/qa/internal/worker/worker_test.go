package worker

import (
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/bounty"
)

func TestWorkerSpecsAndPayloadValidation(t *testing.T) {
	eng := bounty.Engine{}
	exp := BountyExpireHandler(eng)
	if exp.ID != api.JobKindBountyExpire || exp.Kind != api.JobKindBountyExpire || exp.Queue != jobs.QueueGeneral {
		t.Fatalf("unexpected expire handler spec: %+v", exp)
	}
	if err := exp.Handle(t.Context(), jobs.JobContext{Payload: []byte("{bad")}); err == nil {
		t.Fatal("expected error for malformed payload")
	}
	if err := exp.Handle(t.Context(), jobs.JobContext{Payload: []byte(`{"questionId":""}`)}); err == nil {
		t.Fatal("expected error for empty questionId")
	}

	sweep := BountySweepHandler(eng)
	if sweep.ID != api.JobKindBountySweep || sweep.Kind != api.JobKindBountySweep || sweep.Queue != jobs.QueueGeneral {
		t.Fatalf("unexpected sweep handler spec: %+v", sweep)
	}

	sched := BountySweepSchedule()
	if sched.ID != api.ScheduleIDBountySweep || sched.Kind != api.JobKindBountySweep || sched.Queue != jobs.QueueGeneral || sched.Interval != 5*time.Minute {
		t.Fatalf("unexpected sweep schedule spec: %+v", sched)
	}
}
