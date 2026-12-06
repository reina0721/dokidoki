// Package worker binds the heavy background anti-fraud sweep job handler and recurring cron schedule.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
)

const (
	AntifraudHandlerID  = "riskcontrol.antifraud-sweep"
	AntifraudScheduleID = "riskcontrol.antifraud-schedule"
	AntifraudJobKind    = "riskcontrol.antifraud-sweep"
	AntifraudCronExpr   = "*/30 * * * *"
)

// AntifraudWorker executes scheduled anti-fraud telemetry sweeps on the heavy queue.
type AntifraudWorker struct {
	Service api.AntiFraudService
	Logger  *slog.Logger
}

// HandlerSpec returns the heavy job handler contributed to jobs.heavy-handlers@1.
func (w AntifraudWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    AntifraudHandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  AntifraudJobKind,
		Lease: 10 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if w.Service == nil {
				return errors.New("riskcontrol worker requires antifraud service")
			}
			_, err := w.Service.Sweep(ctx, job.Heartbeat)
			if err != nil && w.Logger != nil {
				w.Logger.ErrorContext(ctx, "riskcontrol antifraud sweep failed", slog.String("jobId", job.JobID), slog.Any("err", err))
			}
			return err
		},
	}
}

// ScheduleSpec returns the 30-minute heavy schedule contributed to jobs.heavy-schedules@1.
func ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       AntifraudScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     AntifraudJobKind,
		CronExpr: AntifraudCronExpr,
	}
}
