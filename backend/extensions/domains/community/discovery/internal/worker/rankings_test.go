package worker_test

import (
	"context"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/worker"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

type fakeWorkerStore struct {
	api.Store
	items      []api.DiscoveryItem
	partitions []api.Partition
	boards     map[string][]api.RankingEntry
	prevSnaps  map[string]api.HourlySnapshot
	written    []api.HourlySnapshot
}

func (f *fakeWorkerStore) ListCandidateItems(_ context.Context, q api.ItemQuery) ([]api.DiscoveryItem, error) {
	var out []api.DiscoveryItem
	for _, it := range f.items {
		if q.MinPublished > 0 && it.PublishedAt < q.MinPublished {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

func (f *fakeWorkerStore) ListPartitions(_ context.Context, _ bool) ([]api.Partition, error) {
	return f.partitions, nil
}

func (f *fakeWorkerStore) ReplaceBoardRankings(_ context.Context, board, partition string, entries []api.RankingEntry) error {
	if f.boards == nil {
		f.boards = map[string][]api.RankingEntry{}
	}
	f.boards[board+":"+partition] = entries
	return nil
}

func (f *fakeWorkerStore) GetLatestHourlySnapshots(_ context.Context, _ []string) (map[string]api.HourlySnapshot, error) {
	if f.prevSnaps == nil {
		return map[string]api.HourlySnapshot{}, nil
	}
	return f.prevSnaps, nil
}

func (f *fakeWorkerStore) UpsertHourlySnapshots(_ context.Context, snaps []api.HourlySnapshot) error {
	f.written = append([]api.HourlySnapshot(nil), snaps...)
	return nil
}

func TestRankingsWorkerComputesMultiWindowBoardsAndSurgingDeltas(t *testing.T) {
	now := time.Date(2026, 6, 1, 15, 30, 0, 0, time.UTC)
	nowMs := now.UnixMilli()
	prevHourMs := time.Date(2026, 6, 1, 14, 0, 0, 0, time.UTC).UnixMilli()

	st := &fakeWorkerStore{
		partitions: []api.Partition{
			{Slug: "anime", Level: 1, Visible: true},
			{Slug: "tech", Level: 1, Visible: true},
		},
		items: []api.DiscoveryItem{
			{ItemKey: "video:v1", Kind: api.KindVideo, TargetID: "v1", Partition: "anime", Status: api.ItemStatusActive, Views: 1200, Likes: 200, Coins: 50, PublishedAt: nowMs - int64(2*time.Hour/time.Millisecond)},
			{ItemKey: "moment:m1", Kind: api.KindMoment, TargetID: "m1", Partition: "anime", Status: api.ItemStatusActive, Views: 500, Likes: 120, Reposts: 30, PublishedAt: nowMs - int64(30*time.Hour/time.Millisecond)},
			{ItemKey: "article:a1", Kind: api.KindArticle, TargetID: "a1", Partition: "tech", Status: api.ItemStatusActive, Views: 900, Likes: 80, Favorites: 40, PublishedAt: nowMs - int64(40*time.Hour/time.Millisecond)},
			{ItemKey: "video:old", Kind: api.KindVideo, TargetID: "old", Partition: "anime", Status: api.ItemStatusActive, Views: 5000, Likes: 100, PublishedAt: nowMs - int64(120*time.Hour/time.Millisecond)},
		},
		prevSnaps: map[string]api.HourlySnapshot{
			"video:v1": {ItemKey: "video:v1", HourBucket: prevHourMs, Views: 1000, Likes: 150, Coins: 40},
		},
	}

	w := worker.RankingsWorker{
		Store: st,
		Clock: fixedClock{t: now},
	}
	spec := w.HandlerSpec()
	sched := worker.ScheduleSpec()
	if spec.ID != "discovery.compute-rankings" || sched.CronExpr != "0 * * * *" {
		t.Fatalf("unexpected specs: handler=%+v sched=%+v", spec, sched)
	}

	summary, err := w.Run(context.Background(), nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if summary.ScannedItems != 4 {
		t.Fatalf("ScannedItems=%d, want 4", summary.ScannedItems)
	}
	// Daily (24h) should only contain video:v1.
	if got := st.boards[api.BoardDaily+":"]; len(got) != 1 || got[0].ItemKey != "video:v1" {
		t.Fatalf("daily board mismatch: %+v", got)
	}
	// 3day (72h) should contain v1, m1, a1 (not 120h old).
	if got := st.boards[api.Board3Day+":"]; len(got) != 3 {
		t.Fatalf("3day board len=%d, want 3", len(got))
	}
	// Weekly (168h) should contain all 4.
	if got := st.boards[api.BoardWeekly+":"]; len(got) != 4 {
		t.Fatalf("weekly board len=%d, want 4", len(got))
	}
	// Genre-specific boards.
	if got := st.boards[api.BoardMomentsHot+":"]; len(got) != 1 || got[0].ItemKey != "moment:m1" {
		t.Fatalf("moments_hot mismatch: %+v", got)
	}
	if got := st.boards[api.BoardArticlesHot+":"]; len(got) != 1 || got[0].ItemKey != "article:a1" {
		t.Fatalf("articles_hot mismatch: %+v", got)
	}
	// Partition boards.
	if got := st.boards[api.BoardPartition+":anime"]; len(got) != 2 {
		t.Fatalf("partition:anime len=%d, want 2", len(got))
	}
	if got := st.boards[api.BoardPartition+":tech"]; len(got) != 1 || got[0].ItemKey != "article:a1" {
		t.Fatalf("partition:tech mismatch: %+v", got)
	}

	// Verify 1-hour surging velocity delta for video:v1: dViews=200, dLikes=50, dCoins=10 => 200*1 + 50*5 + 10*10 = 550.
	var v1Snap *api.HourlySnapshot
	for i := range st.written {
		if st.written[i].ItemKey == "video:v1" {
			v1Snap = &st.written[i]
		}
	}
	if v1Snap == nil {
		t.Fatal("missing snapshot for video:v1")
	}
	if v1Snap.DeltaViews != 200 || v1Snap.DeltaLikes != 50 || v1Snap.DeltaCoins != 10 || v1Snap.VelocityScore != 550 {
		t.Fatalf("unexpected v1 velocity snapshot: %+v", v1Snap)
	}
}
