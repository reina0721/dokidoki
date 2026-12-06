// Package worker implements the periodic heavy background job that recomputes
// time-decay multi-window rankings and captures hourly engagement velocity snapshots.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

const (
	HandlerID        = "discovery.compute-rankings"
	ScheduleID       = "discovery.compute-rankings-schedule"
	JobKind          = "discovery.compute-rankings"
	DefaultCronExpr  = "0 * * * *"
	maxBoardEntries  = 200
	maxScanItems     = 5000
	hoursDaily       = 24
	hours3Day        = 72
	hoursWeekly      = 168
	millisPerHour    = int64(time.Hour / time.Millisecond)
)

// RunSummary captures counters from one ranking and hourly snapshot computation pass.
type RunSummary struct {
	ScannedItems     int
	BoardsUpdated    int
	SnapshotsWritten int
	HourBucket       int64
}

// RankingsWorker recomputes time-decay leaderboards and hourly surging velocity snapshots.
type RankingsWorker struct {
	Store      api.Store
	RuntimeCfg runtimecfg.Reader
	Clock      clock.Source
	Logger     *slog.Logger
}

// HandlerSpec returns the heavy job handler contributed to jobs.heavy-handlers@1.
func (w RankingsWorker) HandlerSpec() jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    HandlerID,
		Queue: jobs.QueueHeavy,
		Kind:  JobKind,
		Lease: 15 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			_, err := w.Run(ctx, job.Heartbeat)
			return err
		},
	}
}

// ScheduleSpec returns the hourly heavy job schedule contributed to jobs.heavy-schedules@1.
func ScheduleSpec() jobs.ScheduleSpec {
	return jobs.ScheduleSpec{
		ID:       ScheduleID,
		Queue:    jobs.QueueHeavy,
		Kind:     JobKind,
		CronExpr: DefaultCronExpr,
	}
}

// Run recomputes all six multi-window ranking boards and records hourly velocity snapshots.
func (w RankingsWorker) Run(ctx context.Context, heartbeat func(context.Context, int, string) error) (RunSummary, error) {
	if w.Store == nil {
		return RunSummary{}, errors.New("discovery rankings worker requires store")
	}
	cfg := config.Load(ctx, w.RuntimeCfg)
	now := clock.Now(w.Clock).UTC().UnixMilli()
	hourBucket := ranking.TruncateHourUTC(now)

	reportHeartbeat(ctx, heartbeat, 5, "load_candidates")
	weeklyCutoff := now - hoursWeekly*millisPerHour
	items, err := w.Store.ListCandidateItems(ctx, api.ItemQuery{
		MinPublished: weeklyCutoff,
		Limit:        maxScanItems,
	})
	if err != nil {
		return RunSummary{}, err
	}

	summary := RunSummary{
		ScannedItems: len(items),
		HourBucket:   hourBucket,
	}

	reportHeartbeat(ctx, heartbeat, 25, "compute_boards")

	dailyCutoff := now - hoursDaily*millisPerHour
	threeDayCutoff := now - hours3Day*millisPerHour

	// 1. daily (24h), 2. 3day (72h), 3. weekly (168h), 5. moments_hot (72h), 6. articles_hot (72h).
	dailyEntries := buildBoard(items, api.BoardDaily, "", dailyCutoff, "", cfg, now)
	threeDayEntries := buildBoard(items, api.Board3Day, "", threeDayCutoff, "", cfg, now)
	weeklyEntries := buildBoard(items, api.BoardWeekly, "", weeklyCutoff, "", cfg, now)
	momentsEntries := buildBoard(items, api.BoardMomentsHot, "", threeDayCutoff, api.KindMoment, cfg, now)
	articlesEntries := buildBoard(items, api.BoardArticlesHot, "", threeDayCutoff, api.KindArticle, cfg, now)

	for _, b := range []struct {
		board   string
		part    string
		entries []api.RankingEntry
	}{
		{api.BoardDaily, "", dailyEntries},
		{api.Board3Day, "", threeDayEntries},
		{api.BoardWeekly, "", weeklyEntries},
		{api.BoardMomentsHot, "", momentsEntries},
		{api.BoardArticlesHot, "", articlesEntries},
	} {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if err := w.Store.ReplaceBoardRankings(ctx, b.board, b.part, b.entries); err != nil {
			return summary, err
		}
		summary.BoardsUpdated++
	}

	// 4. Per-partition 72h boards.
	partSet := make(map[string]bool)
	for _, it := range items {
		if p := strings.TrimSpace(it.Partition); p != "" {
			partSet[p] = true
		}
	}
	if partitions, pErr := w.Store.ListPartitions(ctx, false); pErr == nil {
		for _, p := range partitions {
			if p.Level == 1 && p.Slug != "" {
				partSet[p.Slug] = true
			}
		}
	}
	partKeys := make([]string, 0, len(partSet))
	for p := range partSet {
		partKeys = append(partKeys, p)
	}
	slices.Sort(partKeys)
	for _, part := range partKeys {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		var filtered []api.DiscoveryItem
		for _, it := range items {
			if strings.EqualFold(it.Partition, part) || strings.EqualFold(it.SubPartition, part) {
				filtered = append(filtered, it)
			}
		}
		entries := buildBoard(filtered, api.BoardPartition, part, threeDayCutoff, "", cfg, now)
		if err := w.Store.ReplaceBoardRankings(ctx, api.BoardPartition, part, entries); err != nil {
			return summary, err
		}
		summary.BoardsUpdated++
	}

	reportHeartbeat(ctx, heartbeat, 70, "capture_hourly_snapshots")

	// Capture hourly velocity deltas for surging chart.
	keys := make([]string, 0, len(items))
	for _, it := range items {
		k := it.ItemKey
		if k == "" {
			k = api.MakeItemKey(it.Kind, it.TargetID)
		}
		if k != "" {
			keys = append(keys, k)
		}
	}
	prevMap, err := w.Store.GetLatestHourlySnapshots(ctx, keys)
	if err != nil {
		return summary, err
	}

	snapshots := make([]api.HourlySnapshot, 0, len(items))
	for _, it := range items {
		k := it.ItemKey
		if k == "" {
			k = api.MakeItemKey(it.Kind, it.TargetID)
		}
		if k == "" {
			continue
		}
		var baseViews, baseLikes, baseCoins, baseFavs, baseComments, baseReposts int64
		if prev, ok := prevMap[k]; ok {
			if prev.HourBucket == hourBucket {
				// Idempotent recomputation within the same hour bucket: preserve hour-start baseline.
				baseViews = max(prev.Views-prev.DeltaViews, 0)
				baseLikes = max(prev.Likes-prev.DeltaLikes, 0)
				baseCoins = max(prev.Coins-prev.DeltaCoins, 0)
				baseFavs = max(prev.Favorites-prev.DeltaFavorites, 0)
				baseComments = max(prev.Comments-prev.DeltaComments, 0)
				baseReposts = max(prev.Reposts-prev.DeltaReposts, 0)
			} else {
				baseViews = prev.Views
				baseLikes = prev.Likes
				baseCoins = prev.Coins
				baseFavs = prev.Favorites
				baseComments = prev.Comments
				baseReposts = prev.Reposts
			}
		} else if it.PublishedAt < now-hoursDaily*millisPerHour {
			// Established item seen for the first time: establish baseline without a synthetic spike.
			baseViews = it.Views
			baseLikes = it.Likes
			baseCoins = it.Coins
			baseFavs = it.Favorites
			baseComments = it.Comments
			baseReposts = it.Reposts
		}

		dViews := max(it.Views-baseViews, 0)
		dLikes := max(it.Likes-baseLikes, 0)
		dCoins := max(it.Coins-baseCoins, 0)
		dFavs := max(it.Favorites-baseFavs, 0)
		dComments := max(it.Comments-baseComments, 0)
		dReposts := max(it.Reposts-baseReposts, 0)
		vel := ranking.VelocityScore(dViews, dLikes, dCoins, dFavs, dComments, dReposts, cfg)

		snapshots = append(snapshots, api.HourlySnapshot{
			ItemKey:        k,
			Kind:           it.Kind,
			TargetID:       it.TargetID,
			Partition:      it.Partition,
			HourBucket:     hourBucket,
			Views:          it.Views,
			Likes:          it.Likes,
			Coins:          it.Coins,
			Favorites:      it.Favorites,
			Comments:       it.Comments,
			Reposts:        it.Reposts,
			DeltaViews:     dViews,
			DeltaLikes:     dLikes,
			DeltaCoins:     dCoins,
			DeltaFavorites: dFavs,
			DeltaComments:  dComments,
			DeltaReposts:   dReposts,
			VelocityScore:  vel,
			UpdatedAt:      now,
		})
	}
	if len(snapshots) > 0 {
		if err := w.Store.UpsertHourlySnapshots(ctx, snapshots); err != nil {
			return summary, err
		}
		summary.SnapshotsWritten = len(snapshots)
	}

	if w.Logger != nil {
		w.Logger.InfoContext(ctx, "discovery rankings recomputed",
			slog.Int("scannedItems", summary.ScannedItems),
			slog.Int("boardsUpdated", summary.BoardsUpdated),
			slog.Int("snapshotsWritten", summary.SnapshotsWritten),
			slog.Int64("hourBucket", summary.HourBucket),
		)
	}
	reportHeartbeat(ctx, heartbeat, 100, "completed")
	return summary, nil
}

func buildBoard(
	items []api.DiscoveryItem,
	board, partition string,
	minPublished int64,
	onlyKind string,
	cfg config.Settings,
	nowMillis int64,
) []api.RankingEntry {
	entries := make([]api.RankingEntry, 0, len(items))
	for _, it := range items {
		if it.Status != "" && it.Status != api.ItemStatusActive {
			continue
		}
		if minPublished > 0 && it.PublishedAt < minPublished {
			continue
		}
		if onlyKind != "" && !strings.EqualFold(it.Kind, onlyKind) {
			continue
		}
		key := it.ItemKey
		if key == "" {
			key = api.MakeItemKey(it.Kind, it.TargetID)
		}
		if key == "" {
			continue
		}
		it.ItemKey = key
		score := ranking.HotScore(it, cfg, nowMillis)
		it.HotScore = score
		entries = append(entries, api.RankingEntry{
			Board:     board,
			Partition: partition,
			ItemKey:   key,
			Kind:      it.Kind,
			TargetID:  it.TargetID,
			Score:     score,
			Item:      it,
			UpdatedAt: nowMillis,
		})
	}
	slices.SortFunc(entries, func(a, b api.RankingEntry) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.Item.PublishedAt != b.Item.PublishedAt {
			if a.Item.PublishedAt > b.Item.PublishedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ItemKey, b.ItemKey)
	})
	if len(entries) > maxBoardEntries {
		entries = entries[:maxBoardEntries]
	}
	for i := range entries {
		entries[i].Rank = i + 1
	}
	return entries
}

func reportHeartbeat(ctx context.Context, fn func(context.Context, int, string) error, pct int, stage string) {
	if fn == nil {
		return
	}
	// Job progress heartbeats are advisory; lease expiry is handled by the worker loop.
	_ = fn(ctx, pct, stage)
}
