// Package worker implements the heavy background job handlers and recurring
// schedules owned by domains.storefront (VIP renewal/grace/expiry & monthly
// benefit dispatch, expired showcase stock reservation release, and decoration
// mall grant retries).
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
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/internal/config"
)

const (
	// DefaultVIPSweepCronExpr runs VIP renewals, grace transitions, and monthly benefit grants every 15 minutes.
	DefaultVIPSweepCronExpr = "*/15 * * * *"
	// DefaultShowcaseSweepCronExpr releases expired unpaid showcase reservations every 5 minutes.
	DefaultShowcaseSweepCronExpr = "*/5 * * * *"
)

// StorefrontWorker runs heavy background sweeps and decoration grant retries for domains.storefront.
type StorefrontWorker struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpecs returns all heavy job handlers contributed to jobs.heavy-handlers@1.
func (w *StorefrontWorker) HandlerSpecs() []jobs.HandlerSpec {
	return []jobs.HandlerSpec{
		{
			ID:    api.JobKindSweepVIPSubscriptions,
			Queue: jobs.QueueHeavy,
			Kind:  api.JobKindSweepVIPSubscriptions,
			Lease: 10 * time.Minute,
			Handle: func(ctx context.Context, job jobs.JobContext) error {
				_, err := w.RunVIPSweep(ctx, job.Heartbeat)
				return err
			},
		},
		{
			ID:    api.JobKindSweepShowcaseReservations,
			Queue: jobs.QueueHeavy,
			Kind:  api.JobKindSweepShowcaseReservations,
			Lease: 5 * time.Minute,
			Handle: func(ctx context.Context, job jobs.JobContext) error {
				_, err := w.RunShowcaseReservationSweep(ctx, job.Heartbeat)
				return err
			},
		},
		{
			ID:    api.JobKindRetryDecorationGrant,
			Queue: jobs.QueueHeavy,
			Kind:  api.JobKindRetryDecorationGrant,
			Lease: 2 * time.Minute,
			Handle: func(ctx context.Context, job jobs.JobContext) error {
				return w.HandleRetryDecorationGrant(ctx, job.Payload)
			},
		},
	}
}

// ScheduleSpecs returns all recurring heavy job schedules contributed to jobs.heavy-schedules@1.
func ScheduleSpecs() []jobs.ScheduleSpec {
	return []jobs.ScheduleSpec{
		{
			ID:       api.ScheduleIDVIPSweep,
			Queue:    jobs.QueueHeavy,
			Kind:     api.JobKindSweepVIPSubscriptions,
			CronExpr: DefaultVIPSweepCronExpr,
		},
		{
			ID:       api.ScheduleIDShowcaseSweep,
			Queue:    jobs.QueueHeavy,
			Kind:     api.JobKindSweepShowcaseReservations,
			CronExpr: DefaultShowcaseSweepCronExpr,
		},
	}
}

// RunVIPSweep executes one VIP renewal, grace-period expiry, and monthly coin/coupon dispatch cycle.
func (w *StorefrontWorker) RunVIPSweep(ctx context.Context, heartbeat func(context.Context, int, string) error) (api.VIPSweepSummary, error) {
	if w == nil || w.Store == nil {
		return api.VIPSweepSummary{}, errors.New("storefront worker requires store")
	}
	cfg := config.Load(ctx, w.RuntimeCfg)
	if !cfg.Enabled {
		return api.VIPSweepSummary{}, nil
	}
	reportHeartbeat(ctx, heartbeat, 10, "vip_sweep_start")
	summary, err := w.Store.SweepVIPSubscriptions(ctx, clock.Now(w.Clock).UnixMilli())
	if err != nil {
		return summary, err
	}
	reportHeartbeat(ctx, heartbeat, 100, "vip_sweep_done")
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "storefront vip sweep completed",
			"renewed", summary.RenewedCount,
			"entered_grace", summary.EnteredGraceCount,
			"expired", summary.ExpiredCount,
			"benefits_dispatched", summary.BenefitsDispatched,
			"benefit_failures", summary.BenefitFailureCount,
		)
	}
	return summary, nil
}

// RunShowcaseReservationSweep expires overdue unpaid showcase orders and releases reserved stock.
func (w *StorefrontWorker) RunShowcaseReservationSweep(ctx context.Context, heartbeat func(context.Context, int, string) error) (int, error) {
	if w == nil || w.Store == nil {
		return 0, errors.New("storefront worker requires store")
	}
	reportHeartbeat(ctx, heartbeat, 10, "showcase_sweep_start")
	expired, err := w.Store.SweepExpiredShowcaseReservations(ctx, clock.Now(w.Clock).UnixMilli())
	if err != nil {
		return expired, err
	}
	reportHeartbeat(ctx, heartbeat, 100, "showcase_sweep_done")
	if w.Logger != nil && expired > 0 {
		w.Logger.InfoContext(ctx, "storefront showcase reservation sweep released expired orders", "expired", expired)
	}
	return expired, nil
}

type retryGrantPayload struct {
	OrderID string `json:"orderId"`
}

// HandleRetryDecorationGrant retries granting digital decorations for a grant_pending mall order.
func (w *StorefrontWorker) HandleRetryDecorationGrant(ctx context.Context, payload []byte) error {
	if w == nil || w.Store == nil {
		return errors.New("storefront worker requires store")
	}
	var req retryGrantPayload
	if err := json.Unmarshal(payload, &req); err != nil {
		return err
	}
	orderID := strings.TrimSpace(req.OrderID)
	if orderID == "" {
		return api.ErrInvalidInput
	}
	_, err := w.Store.RetryMallOrderGrant(ctx, orderID, clock.Now(w.Clock).UnixMilli())
	return err
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn != nil {
		_ = fn(ctx, pct, stage)
	}
}
