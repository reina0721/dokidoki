// Package worker implements the periodic heavy background job that auto-accepts
// overdue submitted brand deals past autoAcceptAt and releases escrow to creators.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/internal/config"
)

const (
	HandlerID       = api.JobKindAutoAccept
	ScheduleID      = api.ScheduleIDAutoAccept
	JobKind         = api.JobKindAutoAccept
	DefaultCronExpr = "*/15 * * * *"
	defaultBatch    = 100
)

// AutoAcceptWorker sweeps submitted brand deals whose autoAcceptAt deadline has passed.
type AutoAcceptWorker struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpec returns the heavy job handler contributed to jobs.heavy-handlers@1.
func (w AutoAcceptWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  JobKind,
		Lease: 10 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			_, err := w.Run(ctx, job.Heartbeat)
			return err
		},
	}
}

// ScheduleSpec returns the recurring heavy schedule contributed to jobs.heavy-schedules@1.
func ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       ScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     JobKind,
		CronExpr: DefaultCronExpr,
	}
}

// Run scans overdue submitted deals and releases their frozen escrow cleanly.
func (w AutoAcceptWorker) Run(ctx context.Context, heartbeat func(context.Context, int, string) error) (api.AutoAcceptSummary, error) {
	if w.Store == nil {
		return api.AutoAcceptSummary{}, errors.New("promotions auto-accept worker requires store")
	}
	cfg := config.Load(ctx, w.RuntimeCfg)
	if !cfg.Enabled {
		return api.AutoAcceptSummary{}, nil
	}
	reportHeartbeat(ctx, heartbeat, 10, "scan_overdue_deals")
	now := clock.Now(w.Clock).UTC().UnixMilli()
	summary, err := w.Store.AutoAcceptOverdueDeals(ctx, now, defaultBatch)
	if err != nil {
		return summary, err
	}
	if w.Logger != nil && (summary.Accepted > 0 || summary.Failed > 0) {
		w.Logger.InfoContext(ctx, "promotions brand-deal auto-accept sweep completed",
			slog.Int("scanned", summary.Scanned),
			slog.Int("accepted", summary.Accepted),
			slog.Int("failed", summary.Failed),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Advisory job progress heartbeats do not govern transaction safety or lease cancellation.
	_ = fn(ctx, pct, stage)
}
