package analytics

import (
	"fmt"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/studio/api"
)

func TestDeterministicFNV1aCoverBucketingAndEvaluation(t *testing.T) {
	expID := "exp-cover-001"
	first := AssignExperimentVariant(expID, "viewer-42")
	for range 20 {
		if got := AssignExperimentVariant(expID, "viewer-42"); got != first {
			t.Fatalf("non-deterministic bucket: want %s got %s", first, got)
		}
	}

	var countA, countB int
	for i := range 1000 {
		v := AssignExperimentVariant(expID, fmt.Sprintf("viewer-%d", i))
		if v == api.VariantA {
			countA++
		} else if v == api.VariantB {
			countB++
		} else {
			t.Fatalf("unexpected variant %q", v)
		}
	}
	if countA < 420 || countB < 420 {
		t.Fatalf("expected balanced ~50/50 split over 1000 viewers, got A=%d B=%d", countA, countB)
	}

	outcome := EvaluateExperiment(1000, 120, 1000, 210)
	if outcome.Winner != api.VariantB {
		t.Fatalf("expected VariantB winner, got %+v", outcome)
	}
	if outcome.CTRA != 0.12 || outcome.CTRB != 0.21 {
		t.Fatalf("unexpected CTRs: %+v", outcome)
	}
	if outcome.Confidence < 0.99 {
		t.Fatalf("expected high confidence (>0.99), got %+v", outcome)
	}

	tie := EvaluateExperiment(500, 50, 500, 50)
	if tie.Winner != api.VariantTie {
		t.Fatalf("expected tie, got %+v", tie)
	}
}

func TestPeriodOverPeriodKPILedger(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	curStart, curEnd, prevStart, prevEnd := DateWindow(now, 7)
	if curStart != "2026-12-01" || curEnd != "2026-12-07" {
		t.Fatalf("unexpected current window: %s..%s", curStart, curEnd)
	}
	if prevStart != "2026-11-24" || prevEnd != "2026-11-30" {
		t.Fatalf("unexpected previous window: %s..%s", prevStart, prevEnd)
	}

	curRows := []api.DailyMetric{
		{Date: "2026-12-01", NewFollowers: 20, Unfollowers: 5, Impressions: 1000, Views: 400, Reads: 100, Likes: 80, Coins: 10, Favorites: 20, Reposts: 5, Comments: 10},
		{Date: "2026-12-07", NewFollowers: 30, Unfollowers: 5, Impressions: 2000, Views: 600, Reads: 0, Likes: 120, Coins: 20, Favorites: 30, Reposts: 10, Comments: 20},
	}
	prevRows := []api.DailyMetric{
		{Date: "2026-11-25", NewFollowers: 25, Unfollowers: 5, Impressions: 1500, Views: 500, Reads: 0, Likes: 50, Coins: 5, Favorites: 10, Reposts: 5, Comments: 5},
	}

	ov := BuildOverview(api.Range7d, 7, curStart, curEnd, curRows, prevRows, "author-1")
	if len(ov.Series) != 7 {
		t.Fatalf("expected 7 daily rows (with zero-filled gaps), got %d", len(ov.Series))
	}
	if ov.Totals.NetFollowers != 40 || ov.PreviousTotals.NetFollowers != 20 {
		t.Fatalf("unexpected netFollowers: cur=%d prev=%d", ov.Totals.NetFollowers, ov.PreviousTotals.NetFollowers)
	}
	// Net followers doubled from 20 to 40 -> +100%
	if ov.DeltaPercent.NetFollowers != 100 {
		t.Fatalf("expected +100%% delta on netFollowers, got %v", ov.DeltaPercent.NetFollowers)
	}
	// Views doubled from 500 to 1000 -> +100%
	if ov.DeltaPercent.Views != 100 {
		t.Fatalf("expected +100%% delta on views, got %v", ov.DeltaPercent.Views)
	}
	// Current engagement rate = (200+30+50+15+30) / (1000+100) = 325/1100 = 0.2955
	if ov.Totals.EngagementRate != 0.2955 {
		t.Fatalf("expected engagementRate 0.2955, got %v", ov.Totals.EngagementRate)
	}
}

func TestWorkRetentionFunnelAndAnonymousAudience(t *testing.T) {
	funnel := BuildFunnelSummary(api.WorkFunnel{
		WorkKind:    api.DraftKindVideo,
		WorkRef:     "vid-1",
		Impressions: 2000,
		Clicks:      300,
		BucketCounts: map[int]int64{
			0:   300,
			10:  270,
			50:  180,
			100: 90,
		},
		Sources: api.TrafficSources{
			Feed:    150,
			Search:  80,
			Ranking: 40,
			Direct:  30,
		},
	})
	if funnel.CTR != 0.15 {
		t.Fatalf("expected CTR 0.15, got %v", funnel.CTR)
	}
	if len(funnel.Buckets) != 11 {
		t.Fatalf("expected 11 decile retention buckets (0..100%%), got %d", len(funnel.Buckets))
	}
	if funnel.Buckets[0].Rate != 1.0 || funnel.Buckets[10].Rate != 0.3 {
		t.Fatalf("unexpected retention rates: 0%%=%v 100%%=%v", funnel.Buckets[0].Rate, funnel.Buckets[10].Rate)
	}
	if funnel.AvgCompletionRate <= 0 {
		t.Fatalf("expected positive avgCompletionRate, got %v", funnel.AvgCompletionRate)
	}

	aud := AggregateAudience(api.Range30d, 30, "2026-11-08", "2026-12-07", []api.AudienceProfileDay{
		{
			Date:             "2026-12-06",
			ActiveHours:      [24]int64{0, 0, 0, 0, 0, 0, 0, 0, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 50},
			Devices:          api.DeviceDistribution{Web: 40, IOS: 30, Android: 25, TV: 5},
			NewViewers:       60,
			ReturningViewers: 40,
			InterestTags:     map[string]int64{"anime": 80, "music": 20},
		},
	}, 10)
	if aud.ActiveHours[20] != 50 || aud.Devices.Web != 40 {
		t.Fatalf("unexpected audience buckets: %+v", aud)
	}
	if aud.NewVsReturning.NewRatio != 0.6 || aud.NewVsReturning.ReturningRatio != 0.4 {
		t.Fatalf("unexpected new/returning ratio: %+v", aud.NewVsReturning)
	}
	if len(aud.InterestTags) != 2 || aud.InterestTags[0].Tag != "anime" || aud.InterestTags[0].Ratio != 0.8 {
		t.Fatalf("unexpected interest tags: %+v", aud.InterestTags)
	}
}
