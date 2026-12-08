// Package worker implements the periodic heavy background job and on-demand
// rollup engine that computes daily site-wide BI snapshots and D1/D7/D30 cohorts.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/collector"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/metrics"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/analytics/internal/policy"
)

const (
	HandlerID       = "analytics.daily-rollup"
	ScheduleID      = "analytics.daily-rollup-schedule"
	JobKind         = "analytics.daily-rollup"
	DefaultCronExpr = "*/30 * * * *"
)

// RollupWorker executes daily operational BI rollups and cohort retention computation.
type RollupWorker struct {
	Store      api.Store
	Collectors *collector.Registry
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpec returns the heavy job handler contributed to jobs.heavy-handlers@1.
func (w *RollupWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  JobKind,
		Lease: 15 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			_, err := w.RunScheduled(ctx, job.Heartbeat)
			return err
		},
	}
}

// ScheduleSpec returns the recurring heavy job schedule contributed to jobs.heavy-schedules@1.
func ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       ScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     JobKind,
		CronExpr: DefaultCronExpr,
	}
}

// RunScheduled runs the periodic rollup over yesterday and today (UTC) so late-arriving
// end-of-day events and D1/D7/D30 retention cohorts converge cleanly.
func (w *RollupWorker) RunScheduled(ctx context.Context, heartbeat func(context.Context, int, string) error) (api.RangeRollupSummary, error) {
	if w == nil || w.Store == nil {
		return api.RangeRollupSummary{}, errors.New("site bi rollup worker requires store")
	}
	cfg := policy.Load(ctx, w.RuntimeCfg)
	if !cfg.Enabled {
		if w.Logger != nil {
			w.Logger.InfoContext(ctx, "site bi scheduled rollup skipped because disabled")
		}
		return api.RangeRollupSummary{}, nil
	}

	now := clock.Now(w.Clock).UTC()
	today := metrics.FormatDayKey(now)
	yesterday, err := metrics.ShiftDayKey(today, -1)
	if err != nil {
		return api.RangeRollupSummary{}, err
	}

	reportHeartbeat(ctx, heartbeat, 10, "rollup_yesterday")
	ySummary, err := w.RollupDay(ctx, yesterday)
	if err != nil {
		return api.RangeRollupSummary{}, err
	}

	reportHeartbeat(ctx, heartbeat, 60, "rollup_today")
	tSummary, err := w.RollupDay(ctx, today)
	if err != nil {
		return api.RangeRollupSummary{}, err
	}

	cohortsByDay := map[string]api.CohortSnapshot{}
	for _, c := range ySummary.Cohorts {
		cohortsByDay[c.CohortDay] = c
	}
	for _, c := range tSummary.Cohorts {
		cohortsByDay[c.CohortDay] = c
	}
	cohortDays := slices.Sorted(maps.Keys(cohortsByDay))
	cohorts := make([]api.CohortSnapshot, 0, len(cohortDays))
	for _, d := range cohortDays {
		cohorts = append(cohorts, cohortsByDay[d])
	}

	summary := api.RangeRollupSummary{
		FromDay:        yesterday,
		ToDay:          today,
		DaysComputed:   2,
		CohortsUpdated: len(cohorts),
		Daily:          []api.DailySnapshot{ySummary.Daily, tSummary.Daily},
		Cohorts:        cohorts,
	}
	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "site bi scheduled rollup completed",
			slog.String("fromDay", summary.FromDay),
			slog.String("toDay", summary.ToDay),
			slog.Int("daysComputed", summary.DaysComputed),
			slog.Int("cohortsUpdated", summary.CohortsUpdated),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

// RollupDay computes and persists the daily BI snapshot for dayKey plus refreshed
// D1/D7/D30 cohort snapshots impacted by activity on dayKey.
func (w *RollupWorker) RollupDay(ctx context.Context, dayKey string) (api.DailyRollupSummary, error) {
	if w == nil || w.Store == nil {
		return api.DailyRollupSummary{}, api.ErrUnavailable
	}
	if _, err := metrics.ParseDayKey(dayKey); err != nil {
		return api.DailyRollupSummary{}, api.ErrInvalidDateRange
	}
	cfg := policy.Load(ctx, w.RuntimeCfg)
	if !cfg.Enabled {
		return api.DailyRollupSummary{}, api.ErrDisabled
	}

	snap, err := w.computeDaily(ctx, dayKey, cfg)
	if err != nil {
		return api.DailyRollupSummary{}, err
	}
	if err := w.Store.SaveDailySnapshot(ctx, snap); err != nil {
		return api.DailyRollupSummary{}, err
	}

	cohortDays, err := impactedCohortDays(dayKey)
	if err != nil {
		return api.DailyRollupSummary{}, err
	}
	cohorts := make([]api.CohortSnapshot, 0, len(cohortDays))
	for _, cDay := range cohortDays {
		if err := ctx.Err(); err != nil {
			return api.DailyRollupSummary{}, err
		}
		cSnap, err := w.computeCohort(ctx, cDay)
		if err != nil {
			return api.DailyRollupSummary{}, err
		}
		if err := w.Store.SaveCohortSnapshot(ctx, cSnap); err != nil {
			return api.DailyRollupSummary{}, err
		}
		cohorts = append(cohorts, cSnap)
	}
	return api.DailyRollupSummary{
		Daily:   snap,
		Cohorts: cohorts,
	}, nil
}

// RollupRange computes and persists daily and cohort snapshots across inclusive [fromDay, toDay].
func (w *RollupWorker) RollupRange(ctx context.Context, fromDay, toDay string) (api.RangeRollupSummary, error) {
	if w == nil || w.Store == nil {
		return api.RangeRollupSummary{}, api.ErrUnavailable
	}
	cfg := policy.Load(ctx, w.RuntimeCfg)
	if !cfg.Enabled {
		return api.RangeRollupSummary{}, api.ErrDisabled
	}
	days, err := metrics.EnumerateDays(fromDay, toDay)
	if err != nil {
		return api.RangeRollupSummary{}, err
	}
	if len(days) > cfg.MaxQueryRangeDays {
		return api.RangeRollupSummary{}, api.ErrRangeTooLarge
	}

	daily := make([]api.DailySnapshot, 0, len(days))
	cohortSet := map[string]bool{}
	for _, d := range days {
		if err := ctx.Err(); err != nil {
			return api.RangeRollupSummary{}, err
		}
		snap, err := w.computeDaily(ctx, d, cfg)
		if err != nil {
			return api.RangeRollupSummary{}, err
		}
		if err := w.Store.SaveDailySnapshot(ctx, snap); err != nil {
			return api.RangeRollupSummary{}, err
		}
		daily = append(daily, snap)

		impacted, err := impactedCohortDays(d)
		if err != nil {
			return api.RangeRollupSummary{}, err
		}
		for _, cd := range impacted {
			cohortSet[cd] = true
		}
	}

	cohortDays := slices.Sorted(maps.Keys(cohortSet))
	cohorts := make([]api.CohortSnapshot, 0, len(cohortDays))
	for _, cDay := range cohortDays {
		if err := ctx.Err(); err != nil {
			return api.RangeRollupSummary{}, err
		}
		cSnap, err := w.computeCohort(ctx, cDay)
		if err != nil {
			return api.RangeRollupSummary{}, err
		}
		if err := w.Store.SaveCohortSnapshot(ctx, cSnap); err != nil {
			return api.RangeRollupSummary{}, err
		}
		cohorts = append(cohorts, cSnap)
	}

	return api.RangeRollupSummary{
		FromDay:        fromDay,
		ToDay:          toDay,
		DaysComputed:   len(daily),
		CohortsUpdated: len(cohorts),
		Daily:          daily,
		Cohorts:        cohorts,
	}, nil
}

func (w *RollupWorker) computeDaily(ctx context.Context, dayKey string, cfg policy.Config) (api.DailySnapshot, error) {
	now := clock.Now(w.Clock).UTC()
	mauStart, err := metrics.RollingMAUStart(dayKey)
	if err != nil {
		return api.DailySnapshot{}, err
	}
	agg, err := w.Store.AggregateDayEvents(ctx, dayKey, int64(cfg.ModerationSLATargetSeconds))
	if err != nil {
		return api.DailySnapshot{}, err
	}
	dau, err := w.Store.CountActiveActors(ctx, dayKey, dayKey)
	if err != nil {
		return api.DailySnapshot{}, err
	}
	mau, err := w.Store.CountActiveActors(ctx, mauStart, dayKey)
	if err != nil {
		return api.DailySnapshot{}, err
	}
	newUsers, err := w.Store.CountNewUsers(ctx, dayKey)
	if err != nil {
		return api.DailySnapshot{}, err
	}
	if agg.EventNewUsers > newUsers {
		newUsers = agg.EventNewUsers
	}
	activeCreators, err := w.Store.CountActiveCreators(ctx, dayKey)
	if err != nil {
		return api.DailySnapshot{}, err
	}

	liveCounters := map[string]int64{}
	if w.Collectors != nil {
		liveCounters = w.Collectors.CollectAll(ctx, dayKey, func(name string, cErr error) {
			if w.Logger != nil {
				w.Logger.WarnContext(ctx, "site bi collector failed",
					slog.String("collector", name),
					slog.String("dayKey", dayKey),
					slog.String("error", cErr.Error()),
				)
			}
		})
	}

	backlog := agg.ModerationBacklog
	if v, ok := liveCounters["moderation.backlog"]; ok {
		backlog = max(v, 0)
	} else if v, ok := liveCounters["moderationBacklog"]; ok {
		backlog = max(v, 0)
	}

	collectorGrossCents, collectorCoinIssued, collectorCoinSpent := foldRevenueCounters(liveCounters)

	createdByGenre := agg.ContentCreated
	if createdByGenre == nil {
		createdByGenre = map[string]int64{}
	}

	return api.DailySnapshot{
		DayKey:                  dayKey,
		DAU:                     dau,
		MAU:                     mau,
		NewUsers:                newUsers,
		ActiveCreators:          activeCreators,
		ContentCreated:          createdByGenre,
		ContentCreatedTotal:     agg.ContentCreatedTotal,
		ContentConsumed:         agg.ContentConsumed,
		Interactions:            agg.Interactions,
		ModerationBacklog:       backlog,
		ModerationResolved:      agg.ModerationResolved,
		ModerationAvgSLASeconds: metrics.AvgSLASeconds(agg.ModerationTotalSLASecs, agg.ModerationResolved),
		ModerationBreachedSLA:   agg.ModerationBreachedSLA,
		RevenueGrossCents:       agg.RevenueGrossCents + collectorGrossCents,
		CoinIssued:              agg.CoinIssued + collectorCoinIssued,
		CoinSpent:               agg.CoinSpent + collectorCoinSpent,
		CollectorCounters:       liveCounters,
		ComputedAt:              now,
	}, nil
}

func foldRevenueCounters(counters map[string]int64) (grossCents, coinIssued, coinSpent int64) {
	for rawKey, v := range counters {
		if v <= 0 {
			continue
		}
		switch {
		case matchesCounterMetric(rawKey, "revenue.gross_cents"):
			grossCents += v
		case matchesCounterMetric(rawKey, "revenue.coin_issued"):
			coinIssued += v
		case matchesCounterMetric(rawKey, "revenue.coin_spent"):
			coinSpent += v
		}
	}
	return grossCents, coinIssued, coinSpent
}

func matchesCounterMetric(rawKey, canonical string) bool {
	key := strings.ToLower(strings.TrimSpace(rawKey))
	return key == canonical ||
		strings.HasSuffix(key, "."+canonical) ||
		strings.HasPrefix(key, canonical+".")
}

func (w *RollupWorker) computeCohort(ctx context.Context, cohortDay string) (api.CohortSnapshot, error) {
	now := clock.Now(w.Clock).UTC()
	d1Day, err := metrics.ShiftDayKey(cohortDay, 1)
	if err != nil {
		return api.CohortSnapshot{}, err
	}
	d7Day, err := metrics.ShiftDayKey(cohortDay, 7)
	if err != nil {
		return api.CohortSnapshot{}, err
	}
	d30Day, err := metrics.ShiftDayKey(cohortDay, 30)
	if err != nil {
		return api.CohortSnapshot{}, err
	}
	size, d1, d7, d30, err := w.Store.ComputeCohortRetention(ctx, cohortDay, d1Day, d7Day, d30Day)
	if err != nil {
		return api.CohortSnapshot{}, err
	}
	return api.CohortSnapshot{
		CohortDay:   cohortDay,
		CohortSize:  size,
		D1Retained:  d1,
		D7Retained:  d7,
		D30Retained: d30,
		D1Rate:      metrics.RetentionRate(d1, size),
		D7Rate:      metrics.RetentionRate(d7, size),
		D30Rate:     metrics.RetentionRate(d30, size),
		ComputedAt:  now,
	}, nil
}

func impactedCohortDays(dayKey string) ([]string, error) {
	offsets := []int{-30, -7, -1, 0}
	out := make([]string, 0, len(offsets))
	for _, delta := range offsets {
		d, err := metrics.ShiftDayKey(dayKey, delta)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Job progress heartbeats are advisory; lease expiry is governed by the heavy worker runner.
	_ = fn(ctx, pct, stage)
}
