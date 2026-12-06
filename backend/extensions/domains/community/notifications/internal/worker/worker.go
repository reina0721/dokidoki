// Package worker binds durable job handlers and recurring schedules for
// subscription fanout (QueueGeneral) and hourly timezone email digests (QueueHeavy).
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/notifications/api"
)

const (
	fanoutJobLease = 3 * time.Minute
	digestJobLease = 10 * time.Minute
	digestCronExpr = "0 * * * *"
)

// fanoutPayload mirrors the camelCase JSON keys emitted by EnqueueFanout via
// case-insensitive field matching without json tags.
type fanoutPayload struct {
	AuthorAccountID       string
	AuthorUID             int64
	EventType             string
	TargetKind            string
	TargetID              string
	Title                 string
	Summary               string
	LinkPath              string
	ExplicitSubscriberIDs []string
	UseSpecialFollowers   bool
}

// FanoutHandler builds the jobs.handlers@1 spec for kind "notifications.fanout" on QueueGeneral.
func FanoutHandler(dispatcher api.Dispatcher) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindFanout,
		Queue: jobs.QueueGeneral,
		Kind:  api.JobKindFanout,
		Lease: fanoutJobLease,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if dispatcher == nil {
				return api.ErrUnavailable
			}
			var payload fanoutPayload
			if err := json.Unmarshal(job.Payload, &payload); err != nil {
				return errors.New("malformed fanout job payload")
			}
			ev := api.FanoutEvent{
				AuthorAccountID:       payload.AuthorAccountID,
				AuthorUID:             payload.AuthorUID,
				EventType:             payload.EventType,
				TargetKind:            payload.TargetKind,
				TargetID:              payload.TargetID,
				Title:                 payload.Title,
				Summary:               payload.Summary,
				LinkPath:              payload.LinkPath,
				ExplicitSubscriberIDs: payload.ExplicitSubscriberIDs,
				UseSpecialFollowers:   payload.UseSpecialFollowers,
			}
			_, err := dispatcher.ProcessFanout(ctx, ev, job.Heartbeat)
			return err
		},
	}
}

// DigestHandler builds the jobs.heavy-handlers@1 spec for hourly timezone email digests on QueueHeavy.
func DigestHandler(dispatcher api.Dispatcher) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindEmailDigest,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindEmailDigest,
		Lease: digestJobLease,
		Handle: func(ctx context.Context, _ jobs.JobContext) error {
			if dispatcher == nil {
				return api.ErrUnavailable
			}
			_, err := dispatcher.RunHourlyDigest(ctx)
			return err
		},
	}
}

// DigestSchedule builds the jobs.heavy-schedules@1 hourly cron schedule ("0 * * * *") on QueueHeavy.
func DigestSchedule() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.ScheduleIDDigestCron,
		Queue:    jobs.QueueHeavy,
		Kind:     api.JobKindEmailDigest,
		CronExpr: digestCronExpr,
	}
}
