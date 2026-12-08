// Package worker registers durable job handlers and recurring schedules for
// Q&A bounty timeout expiry ("qa.bounty-expire") and 5-minute sweep ("qa.bounty-sweep").
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/internal/bounty"
)

const (
	expireJobLease = 2 * time.Minute
	sweepJobLease  = 5 * time.Minute
	sweepInterval  = 5 * time.Minute
)

// expirePayload mirrors the camelCase JSON key emitted by Engine.CreateQuestion
// via case-insensitive decoding without wire json tags on internal structs.
type expirePayload struct {
	QuestionID string
}

// BountyExpireHandler builds the jobs.handlers@1 spec for delayed single-question bounty expiry.
func BountyExpireHandler(eng bounty.Engine) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindBountyExpire,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindBountyExpire,
		Lease: expireJobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			var p expirePayload
			if err := json.Unmarshal(job.Payload, &p); err != nil {
				return errors.New("malformed qa bounty expire job payload")
			}
			if strings.TrimSpace(p.QuestionID) == "" {
				return errors.New("qa bounty expire job requires questionId")
			}
			_, err := eng.ExpireQuestionBounty(ctx, p.QuestionID)
			return err
		},
	}
}

// BountySweepHandler builds the jobs.handlers@1 spec for periodic expired-bounty sweeping.
func BountySweepHandler(eng bounty.Engine) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindBountySweep,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindBountySweep,
		Lease: sweepJobLease,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			_, err := eng.SweepExpiredBounties(ctx)
			return err
		},
	}
}

// BountySweepSchedule builds the jobs.schedules@1 5-minute recurring sweep schedule.
func BountySweepSchedule() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.ScheduleIDBountySweep,
		Queue:    jobs.QueueGeneral,
		Kind:     api.JobKindBountySweep,
		Interval: sweepInterval,
	}
}
