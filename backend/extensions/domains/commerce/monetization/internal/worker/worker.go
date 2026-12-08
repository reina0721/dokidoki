// Package worker binds heavy background job handlers and recurring schedules for
// sponsorship expiration/auto-renewal sweeps and periodic creator incentive settlement.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

const (
	SponsorshipSweepCron    = "*/15 * * * *"
	IncentiveSettlementCron = "0 2 1 * *"
)

// MonetizationWorker runs scheduled heavy sponsorship renewal/grace/expiration sweeps
// and monthly creator traffic-sharing incentive settlement batches.
type MonetizationWorker struct {
	Store  api.Store
	Clock  clock.Source
	Logger *slog.Logger
}

// SponsorshipSweepHandlerSpec returns the heavy handler for sponsorship expiration/auto-renewal.
func (w MonetizationWorker) SponsorshipSweepHandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindSponsorshipSweep,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindSponsorshipSweep,
		Lease: 10 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if w.Store == nil {
				return errors.New("monetization worker requires store")
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 10, "sweeping_sponsorships")
			}
			now := clock.Now(w.Clock).UnixMilli()
			summary, err := w.Store.SweepExpiringSponsorships(ctx, now)
			if err != nil {
				if w.Logger != nil {
					w.Logger.ErrorContext(ctx, "monetization sponsorship sweep failed", slog.String("jobId", job.JobID), slog.Any("err", err))
				}
				return err
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 100, "done")
			}
			if w.Logger != nil {
				w.Logger.InfoContext(ctx, "monetization sponsorship sweep completed",
					slog.Int("autoRenewed", summary.AutoRenewed),
					slog.Int("movedToGrace", summary.MovedToGrace),
					slog.Int("expired", summary.Expired),
					slog.Int("failed", summary.Failed),
				)
			}
			return nil
		},
	}
}

type incentiveJobPayload struct {
	PeriodKey   string
	TriggeredBy string
}

// IncentiveSettlementHandlerSpec returns the heavy handler for periodic incentive settlement.
func (w MonetizationWorker) IncentiveSettlementHandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    api.JobKindIncentiveSettlement,
		Queue: jobs.QueueHeavy,
		Kind:  api.JobKindIncentiveSettlement,
		Lease: 30 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if w.Store == nil {
				return errors.New("monetization worker requires store")
			}
			now := clock.Now(w.Clock).UnixMilli()
			var p incentiveJobPayload
			if len(job.Payload) > 0 {
				_ = json.Unmarshal(job.Payload, &p)
			}
			periodKey := strings.TrimSpace(p.PeriodKey)
			if periodKey == "" {
				periodKey = ledger.PreviousMonthKey(now)
			}
			triggeredBy := strings.TrimSpace(p.TriggeredBy)
			if triggeredBy == "" {
				triggeredBy = "scheduler"
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 10, "settling_incentives")
			}
			run, err := w.Store.RunIncentiveSettlement(ctx, periodKey, triggeredBy, now)
			if err != nil {
				if w.Logger != nil {
					w.Logger.ErrorContext(ctx, "monetization incentive settlement failed",
						slog.String("jobId", job.JobID),
						slog.String("periodKey", periodKey),
						slog.Any("err", err),
					)
				}
				return err
			}
			if job.Heartbeat != nil {
				_ = job.Heartbeat(ctx, 100, "done")
			}
			if w.Logger != nil {
				w.Logger.InfoContext(ctx, "monetization incentive settlement completed",
					slog.String("periodKey", run.PeriodKey),
					slog.Int64("distributedCents", run.DistributedCents),
					slog.Int("eligibleWorks", run.EligibleWorkCount),
					slog.Int("settledCreators", run.SettledCreatorCount),
					slog.Bool("idempotent", run.Idempotent),
				)
			}
			return nil
		},
	}
}

// SponsorshipSweepScheduleSpec returns the 15-minute schedule for sponsorship sweeps.
func SponsorshipSweepScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.ScheduleIDSponsorshipSweep,
		Queue:    jobs.QueueHeavy,
		Kind:     api.JobKindSponsorshipSweep,
		CronExpr: SponsorshipSweepCron,
	}
}

// IncentiveSettlementScheduleSpec returns the monthly schedule settling the prior month's incentive pool.
func IncentiveSettlementScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       api.ScheduleIDIncentiveSettlement,
		Queue:    jobs.QueueHeavy,
		Kind:     api.JobKindIncentiveSettlement,
		CronExpr: IncentiveSettlementCron,
	}
}
