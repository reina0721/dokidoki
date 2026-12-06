package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/hotboard"
)

const (
	HotBoardHandlerID   = "search.refresh-hot-board"
	HotBoardScheduleID  = "search.refresh-hot-board-schedule"
	HotBoardJobKind     = "search.refresh-hot-board"
	HotBoardCronExpr    = "*/10 * * * *"
	maxHotEventsScan    = 50000
	maxComputedHotTerms = 200
)

// HotBoardSummary reports counters from one hot-search board recomputation pass.
type HotBoardSummary struct {
	EventsScanned int
	TermsComputed int
	WindowStart   int64
}

// HotBoardWorker recomputes the time-decayed anti-spam hot search board every 10 minutes.
type HotBoardWorker struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpec returns the heavy queue handler contributed to jobs.heavy-handlers@1.
func (w HotBoardWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HotBoardHandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  HotBoardJobKind,
		Lease: 10 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			_, err := w.Run(ctx, job.Heartbeat)
			return err
		},
	}
}

// HotBoardScheduleSpec returns the 10-minute heavy schedule contributed to jobs.heavy-schedules@1.
func HotBoardScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       HotBoardScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     HotBoardJobKind,
		CronExpr: HotBoardCronExpr,
	}
}

// Run loads anti-spam search events in the configured sliding window, merges editorial
// pin/block/boost rules, and replaces computed hot-board rankings.
func (w HotBoardWorker) Run(ctx context.Context, heartbeat func(context.Context, int, string) error) (HotBoardSummary, error) {
	if w.Store == nil {
		return HotBoardSummary{}, errors.New("search hot-board worker requires store")
	}
	cfg := config.Load(ctx, w.RuntimeCfg)
	now := clock.Now(w.Clock).UTC().UnixMilli()
	windowStart := hotboard.TruncateHourUTC(now - int64(cfg.HotWindowHours)*int64(time.Hour/time.Millisecond))

	reportHeartbeat(ctx, heartbeat, 10, "load_events")
	events, err := w.Store.ListHotEventsSince(ctx, windowStart, maxHotEventsScan)
	if err != nil {
		return HotBoardSummary{}, err
	}

	reportHeartbeat(ctx, heartbeat, 40, "load_curated_board")
	existing, err := w.Store.ListHotBoard(ctx, true, maxComputedHotTerms*2)
	if err != nil {
		return HotBoardSummary{}, err
	}

	reportHeartbeat(ctx, heartbeat, 70, "compute_board")
	computed := hotboard.ComputeBoard(events, existing, now, cfg.HotDecayHalfLifeHours, maxComputedHotTerms)
	if err := w.Store.ReplaceComputedHotBoard(ctx, computed, now); err != nil {
		return HotBoardSummary{}, err
	}

	summary := HotBoardSummary{
		EventsScanned: len(events),
		TermsComputed: len(computed),
		WindowStart:   windowStart,
	}
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "search hot board recomputed",
			slog.Int("eventsScanned", summary.EventsScanned),
			slog.Int("termsComputed", summary.TermsComputed),
			slog.Int64("windowStart", summary.WindowStart),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}
