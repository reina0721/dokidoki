package domain

import (
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/site/operations/api"
)

func TestStrongETagAndIfNoneMatch(t *testing.T) {
	etag1 := StrongETag([]byte(`{"items":[]}`))
	etag2 := StrongETag([]byte(`{"items":[]}`))
	etag3 := StrongETag([]byte(`{"items":[1]}`))

	if strings.HasPrefix(etag1, "W/") {
		t.Fatalf("expected strong ETag without W/ prefix, got %q", etag1)
	}
	if !strings.HasPrefix(etag1, `"`) || !strings.HasSuffix(etag1, `"`) || len(etag1) != 66 {
		t.Fatalf("expected quoted 64-hex SHA-256 ETag, got %q (len=%d)", etag1, len(etag1))
	}
	if etag1 != etag2 {
		t.Fatalf("expected deterministic ETag, got %q vs %q", etag1, etag2)
	}
	if etag1 == etag3 {
		t.Fatalf("expected distinct ETags for distinct payloads")
	}
	if !IfNoneMatchMatches(etag1, etag1) {
		t.Fatal("exact ETag should match")
	}
	if !IfNoneMatchMatches(`"other", `+etag1, etag1) {
		t.Fatal("comma-separated ETag list should match")
	}
	if !IfNoneMatchMatches("*", etag1) {
		t.Fatal("wildcard * should match")
	}
	if IfNoneMatchMatches("W/"+etag1, etag1) {
		t.Fatal("weak ETag must NOT satisfy strong comparison")
	}
	if IfNoneMatchMatches(etag3, etag1) {
		t.Fatal("different ETag must not match")
	}
}

func TestFilterActivePlacementsWindowOrderingAndPopupCap(t *testing.T) {
	now := int64(1000)
	all := []api.Placement{
		{ID: "p-disabled", Kind: api.PlacementKindBanner, Enabled: false, Priority: 100, UpdatedAt: 900},
		{ID: "p-future", Kind: api.PlacementKindBanner, Enabled: true, StartAt: 1001, Priority: 100, UpdatedAt: 900},
		{ID: "p-expired", Kind: api.PlacementKindBanner, Enabled: true, StartAt: 500, EndAt: 1000, Priority: 100, UpdatedAt: 900},
		{ID: "p-banner-low", Kind: api.PlacementKindBanner, Enabled: true, StartAt: 500, EndAt: 2000, Priority: 10, UpdatedAt: 800, Locale: ""},
		{ID: "p-banner-high-old", Kind: api.PlacementKindBanner, Enabled: true, StartAt: 0, EndAt: 0, Priority: 50, UpdatedAt: 700, Locale: "en"},
		{ID: "p-banner-high-new", Kind: api.PlacementKindBanner, Enabled: true, StartAt: 1000, EndAt: 2000, Priority: 50, UpdatedAt: 950, Locale: "en"},
		{ID: "p-banner-ja", Kind: api.PlacementKindBanner, Enabled: true, Priority: 99, UpdatedAt: 999, Locale: "ja"},
		{ID: "p-popup-1", Kind: api.PlacementKindPopupNotice, Enabled: true, Priority: 30, UpdatedAt: 900},
		{ID: "p-popup-2", Kind: api.PlacementKindPopupNotice, Enabled: true, Priority: 20, UpdatedAt: 900},
		{ID: "p-popup-3", Kind: api.PlacementKindPopupNotice, Enabled: true, Priority: 10, UpdatedAt: 900},
	}

	banners := FilterActivePlacements(all, now, api.PlacementKindBanner, "", "en", 2)
	if len(banners) != 3 {
		t.Fatalf("expected 3 active en/all banners, got %d: %+v", len(banners), banners)
	}
	if banners[0].ID != "p-banner-high-new" || banners[1].ID != "p-banner-high-old" || banners[2].ID != "p-banner-low" {
		t.Fatalf("unexpected banner ordering: %s, %s, %s", banners[0].ID, banners[1].ID, banners[2].ID)
	}

	popups := FilterActivePlacements(all, now, api.PlacementKindPopupNotice, "", "", 2)
	if len(popups) != 2 || popups[0].ID != "p-popup-1" || popups[1].ID != "p-popup-2" {
		t.Fatalf("expected popup cap=2 keeping highest priority, got %+v", popups)
	}
}

func TestContestWeightedScoreRankingAndRewardTiers(t *testing.T) {
	// Judge weight 60% => popularity weight 40%.
	if got := ComputeFinalScore(80, 90, 60); got != 86 {
		t.Fatalf("ComputeFinalScore(80, 90, 60) = %v, want 86", got)
	}
	if got := ComputeFinalScore(100, 50, 0); got != 100 {
		t.Fatalf("ComputeFinalScore(100, 50, 0) = %v, want 100", got)
	}
	if got := ComputeFinalScore(100, 50, 100); got != 50 {
		t.Fatalf("ComputeFinalScore(100, 50, 100) = %v, want 50", got)
	}

	entries := []api.ContestEntry{
		{ID: "e3", PopularityScore: 80, JudgeScore: 80, SubmittedAt: 300}, // final=80
		{ID: "e2", PopularityScore: 80, JudgeScore: 80, SubmittedAt: 100}, // final=80 (earlier wins tie!)
		{ID: "e1", PopularityScore: 60, JudgeScore: 95, SubmittedAt: 500}, // final=0.4*60+0.6*95 = 24+57 = 81
		{ID: "e4", PopularityScore: 95, JudgeScore: 70, SubmittedAt: 50},  // final=0.4*95+0.6*70 = 38+42 = 80, judge=70 < 80
	}
	ranked := RankContestEntries(entries, 60)
	wantOrder := []string{"e1", "e2", "e3", "e4"}
	for i, id := range wantOrder {
		if ranked[i].ID != id || ranked[i].Rank != i+1 {
			t.Fatalf("rank[%d] = (%s, rank=%d, final=%v), want (%s, rank=%d)", i, ranked[i].ID, ranked[i].Rank, ranked[i].FinalScore, id, i+1)
		}
	}

	tiers := []api.RewardTier{
		{RankFrom: 1, RankTo: 1, Coins: 1000, BadgeCode: "gold", Title: "Champion"},
		{RankFrom: 2, RankTo: 3, Coins: 500, BadgeCode: "silver", Title: "Runner Up"},
	}
	if !ValidateRewardTiers(tiers) {
		t.Fatal("valid tiers rejected")
	}
	if ValidateRewardTiers([]api.RewardTier{{RankFrom: 1, RankTo: 3, Coins: 10}, {RankFrom: 3, RankTo: 5, Coins: 5}}) {
		t.Fatal("overlapping tiers should be rejected")
	}
	if tier, ok := MatchRewardTier(tiers, 2); !ok || tier.Coins != 500 || tier.BadgeCode != "silver" {
		t.Fatalf("unexpected tier for rank 2: %+v ok=%v", tier, ok)
	}
	if _, ok := MatchRewardTier(tiers, 4); ok {
		t.Fatal("rank 4 should not match any tier")
	}
}

func TestStatusUptimeAndAggregation(t *testing.T) {
	if got := ClassifyHealthStatus(errors.New("dial failed"), 12, 500); got != api.HealthOutage {
		t.Fatalf("expected outage on error, got %q", got)
	}
	if got := ClassifyHealthStatus(nil, 600, 500); got != api.HealthDegraded {
		t.Fatalf("expected degraded on high latency, got %q", got)
	}
	if got := ClassifyHealthStatus(nil, 45, 500); got != api.HealthOperational {
		t.Fatalf("expected operational on low latency, got %q", got)
	}

	samples := []api.HealthSample{
		{ID: "s1", Component: api.ComponentDatabase, Status: api.HealthOperational, LatencyMs: 10, SampledAt: 100},
		{ID: "s2", Component: api.ComponentDatabase, Status: api.HealthOperational, LatencyMs: 20, SampledAt: 200},
		{ID: "s3", Component: api.ComponentDatabase, Status: api.HealthDegraded, LatencyMs: 600, SampledAt: 300},
		{ID: "s4", Component: api.ComponentDatabase, Status: api.HealthOutage, LatencyMs: 0, SampledAt: 400},
		{ID: "s5", Component: api.ComponentSearch, Status: api.HealthOperational, LatencyMs: 30, SampledAt: 400},
	}

	summaries, overall, latestAt := BuildComponentSummaries(samples, 10)
	if overall != api.HealthOutage {
		t.Fatalf("expected overall outage when database latest sample is outage, got %q", overall)
	}
	if latestAt != 400 {
		t.Fatalf("expected latestAt=400, got %d", latestAt)
	}
	dbSummary := summaries[0]
	if dbSummary.Component != api.ComponentDatabase || dbSummary.Uptime24hPercent != 75.0 || dbSummary.OutageCount != 1 || dbSummary.DegradedCount != 1 {
		t.Fatalf("unexpected db summary: %+v", dbSummary)
	}
	if got := ApplyActiveIncidentsToOverall(api.HealthOperational, []api.StatusIncident{{Status: api.IncidentStatusInvestigating, Severity: api.IncidentSeverityCritical}}); got != api.HealthOutage {
		t.Fatalf("critical active incident should escalate overall to outage, got %q", got)
	}
	if got := ApplyActiveIncidentsToOverall(api.HealthOperational, []api.StatusIncident{{Status: api.IncidentStatusResolved, Severity: api.IncidentSeverityCritical}}); got != api.HealthOperational {
		t.Fatalf("resolved incident should not escalate overall, got %q", got)
	}
}
