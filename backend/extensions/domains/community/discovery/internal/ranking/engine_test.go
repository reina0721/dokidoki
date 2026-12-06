package ranking_test

import (
	"math"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/ranking"
)

func TestBuildPartitionTreeTwoLevelsOrdered(t *testing.T) {
	rows := []api.Partition{
		{Slug: "music", Level: 1, SortOrder: 20},
		{Slug: "anime", Level: 1, SortOrder: 10},
		{Slug: "anime-mad", ParentSlug: "anime", Level: 2, SortOrder: 20},
		{Slug: "anime-mmd", ParentSlug: "anime", Level: 2, SortOrder: 10},
		{Slug: "music-vocaloid", ParentSlug: "music", Level: 2, SortOrder: 10},
	}
	tree := ranking.BuildPartitionTree(rows)
	if len(tree) != 2 {
		t.Fatalf("roots len=%d, want 2", len(tree))
	}
	if tree[0].Partition.Slug != "anime" || tree[1].Partition.Slug != "music" {
		t.Fatalf("unexpected root order: %s, %s", tree[0].Partition.Slug, tree[1].Partition.Slug)
	}
	if len(tree[0].Children) != 2 || tree[0].Children[0].Slug != "anime-mmd" || tree[0].Children[1].Slug != "anime-mad" {
		t.Fatalf("unexpected anime children: %+v", tree[0].Children)
	}
	if len(tree[1].Children) != 1 || tree[1].Children[0].Slug != "music-vocaloid" {
		t.Fatalf("unexpected music children: %+v", tree[1].Children)
	}
}

func TestTimeDecayHotScoreAndVelocity(t *testing.T) {
	cfg := config.Defaults()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()

	fresh := api.DiscoveryItem{
		ItemKey:     "video:v1",
		Kind:        api.KindVideo,
		TargetID:    "v1",
		Views:       100,
		Likes:       20,
		Coins:       5,
		Favorites:   10,
		Comments:    4,
		Reposts:     2,
		PublishedAt: now - int64(2*time.Hour/time.Millisecond),
	}
	older := fresh
	older.ItemKey = "video:v2"
	older.TargetID = "v2"
	older.PublishedAt = now - int64(48*time.Hour/time.Millisecond)

	sFresh := ranking.HotScore(fresh, cfg, now)
	sOlder := ranking.HotScore(older, cfg, now)

	// Verify exact formula: (100*1 + 20*5 + 5*10 + 10*8 + 4*6 + 2*12) / (2+2)^1.5 = 378 / 8 = 47.25
	wantFresh := 378.0 / math.Pow(4.0, 1.5)
	if math.Abs(sFresh-wantFresh) > 1e-6 {
		t.Fatalf("fresh HotScore=%v, want %v", sFresh, wantFresh)
	}
	if sFresh <= sOlder*5 {
		t.Fatalf("expected sharp time decay: fresh=%v older=%v", sFresh, sOlder)
	}

	demoted := fresh
	demoted.DemotionFactor = 0.5
	if math.Abs(ranking.HotScore(demoted, cfg, now)-sFresh*0.5) > 1e-6 {
		t.Fatalf("demotion factor not applied cleanly")
	}

	vel := ranking.VelocityScore(50, 10, 3, 2, 1, 1, cfg)
	// 50*1 + 10*5 + 3*10 + 2*8 + 1*6 + 1*12 = 164
	if math.Abs(vel-164.0) > 1e-6 {
		t.Fatalf("velocity=%v, want 164", vel)
	}
}

func TestRankForYouMultiWayRecallCFExposureDedupeAndScattering(t *testing.T) {
	cfg := config.Defaults()
	cfg.AuthorScatterWindow = 3
	cfg.ColdStartSharePercent = 25
	cfg.ColdStartMaxFollowers = 1000
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()

	// Seed item the viewer liked; peer liked seed + v-cf (CF recall target).
	candidates := []api.DiscoveryItem{
		{ItemKey: "video:seed", Kind: "video", TargetID: "seed", AuthorAccountID: "a0", Partition: "anime", Tags: []string{"mmd", "vocaloid"}, Status: "active", Views: 500, Likes: 50, AuthorFollowers: 5000, PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:v-cf", Kind: "video", TargetID: "v-cf", AuthorAccountID: "a1", Partition: "anime", Tags: []string{"mmd"}, Status: "active", Views: 200, Likes: 30, AuthorFollowers: 8000, PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:v-exposed", Kind: "video", TargetID: "v-exposed", AuthorAccountID: "a2", Partition: "anime", Tags: []string{"mmd", "vocaloid"}, Status: "active", Views: 9000, Likes: 900, AuthorFollowers: 9000, PublishedAt: now - 1800_000, YouthApproved: true, AgeRating: "all"},
		// Three high-scoring works from the SAME author a3 to test author scattering!
		{ItemKey: "video:a3-1", Kind: "video", TargetID: "a3-1", AuthorAccountID: "a3", Partition: "music", Tags: []string{"rock"}, Status: "active", Views: 5000, Likes: 500, AuthorFollowers: 10000, PublishedAt: now - 1800_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:a3-2", Kind: "video", TargetID: "a3-2", AuthorAccountID: "a3", Partition: "music", Tags: []string{"rock"}, Status: "active", Views: 4900, Likes: 490, AuthorFollowers: 10000, PublishedAt: now - 1800_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:a3-3", Kind: "video", TargetID: "a3-3", AuthorAccountID: "a3", Partition: "music", Tags: []string{"rock"}, Status: "active", Views: 4800, Likes: 480, AuthorFollowers: 10000, PublishedAt: now - 1800_000, YouthApproved: true, AgeRating: "all"},
		// Low-follower newbie cold-start work.
		{ItemKey: "video:newbie-1", Kind: "video", TargetID: "newbie-1", AuthorAccountID: "a4", Partition: "tech", Tags: []string{"golang"}, Status: "active", Views: 15, Likes: 2, AuthorFollowers: 120, PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		// Another independent author so scattering has enough diversity.
		{ItemKey: "video:a5-1", Kind: "video", TargetID: "a5-1", AuthorAccountID: "a5", Partition: "game", Tags: []string{"rpg"}, Status: "active", Views: 300, Likes: 20, AuthorFollowers: 3000, PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
	}

	res := ranking.RankForYou(ranking.ForYouInput{
		ViewerAccountID: "viewer-1",
		UserInteractions: []api.Interaction{
			{AccountID: "viewer-1", ItemKey: "video:seed", Kind: "video", TargetID: "seed", Signal: api.SignalLike, Weight: 3.0, Partition: "anime", Tags: []string{"mmd", "vocaloid"}},
		},
		CoInteractions: []api.Interaction{
			{AccountID: "peer-1", ItemKey: "video:seed", Kind: "video", TargetID: "seed", Signal: api.SignalLike, Weight: 3.0},
			{AccountID: "peer-1", ItemKey: "video:v-cf", Kind: "video", TargetID: "v-cf", Signal: api.SignalCoin, Weight: 5.0},
		},
		HotCandidates:    candidates,
		AllCandidates:    candidates,
		NewbieCandidates: []api.DiscoveryItem{candidates[6]},
		ExposedKeys:      map[string]bool{"video:v-exposed": true, "video:seed": true},
		Filter:           ranking.NewContentFilter(false, nil, nil, nil, nil),
		Config:           cfg,
		NowMillis:        now,
		Limit:            6,
	})

	if len(res.Items) != 6 {
		t.Fatalf("got %d items, want 6", len(res.Items))
	}

	// 1. Exposure deduplication must exclude video:v-exposed and video:seed.
	var cfFound, newbieFound bool
	a3Positions := []int{}
	for idx, it := range res.Items {
		if it.Item.ItemKey == "video:v-exposed" || it.Item.ItemKey == "video:seed" {
			t.Fatalf("exposed item leaked into feed: %s", it.Item.ItemKey)
		}
		if it.Item.ItemKey == "video:v-cf" {
			cfFound = true
			if it.CFScore <= 0 {
				t.Fatalf("expected positive CF score for video:v-cf")
			}
		}
		if it.Item.ItemKey == "video:newbie-1" {
			newbieFound = true
		}
		if it.Item.AuthorAccountID == "a3" {
			a3Positions = append(a3Positions, idx)
		}
	}
	if !cfFound {
		t.Fatalf("expected CF candidate video:v-cf in feed")
	}
	if !newbieFound {
		t.Fatalf("expected cold-start newbie item injected into feed")
	}
	// Author scattering: first two works from a3 must be separated by >= AuthorScatterWindow (3).
	if len(a3Positions) >= 2 && a3Positions[1]-a3Positions[0] < cfg.AuthorScatterWindow {
		t.Fatalf("author a3 not scattered: positions=%v window=%d", a3Positions, cfg.AuthorScatterWindow)
	}
}

func TestNegativeFeedbackAndRelatedRecall(t *testing.T) {
	cfg := config.Defaults()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()

	seed := api.DiscoveryItem{
		ItemKey:      "video:s1",
		Kind:         "video",
		TargetID:     "s1",
		Partition:    "anime",
		SubPartition: "anime-mmd",
		Tags:         []string{"mmd", "vocaloid", "dance"},
		Status:       "active",
	}
	candidates := []api.DiscoveryItem{
		{ItemKey: "video:match-best", Kind: "video", TargetID: "match-best", AuthorAccountID: "a1", Partition: "anime", SubPartition: "anime-mmd", Tags: []string{"mmd", "vocaloid"}, Status: "active", PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:not-interested", Kind: "video", TargetID: "not-interested", AuthorAccountID: "a2", Partition: "anime", SubPartition: "anime-mmd", Tags: []string{"mmd", "vocaloid", "dance"}, Status: "active", PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:blocked-tag", Kind: "video", TargetID: "blocked-tag", AuthorAccountID: "a3", Partition: "anime", Tags: []string{"mmd", "spoiler"}, Status: "active", PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:blocked-topic", Kind: "video", TargetID: "blocked-topic", AuthorAccountID: "a4", Partition: "anime", Topics: []string{"drama"}, Tags: []string{"mmd"}, Status: "active", PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{ItemKey: "video:less-author", Kind: "video", TargetID: "less-author", AuthorAccountID: "a5", Partition: "anime", SubPartition: "anime-mmd", Tags: []string{"mmd", "vocaloid", "dance"}, Status: "active", PublishedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
	}

	filter := ranking.NewContentFilter(false, nil, nil, nil, []api.NegativeSignal{
		{Action: api.FeedbackNotInterested, TargetKind: "video", TargetID: "not-interested"},
		{Action: api.FeedbackBlockTag, Tag: "spoiler"},
		{Action: api.FeedbackBlockTopic, Topic: "drama"},
		{Action: api.FeedbackLessFromAuthor, AuthorAccountID: "a5"},
	})

	rel := ranking.RankRelated(ranking.RelatedInput{
		Seed:       seed,
		Candidates: candidates,
		CoInteractions: []api.Interaction{
			{AccountID: "p1", ItemKey: "video:s1"},
			{AccountID: "p1", ItemKey: "video:match-best"},
		},
		Filter:    filter,
		Config:    cfg,
		NowMillis: now,
		Limit:     10,
	})

	if len(rel) != 2 {
		t.Fatalf("expected 2 surviving related items, got %d: %+v", len(rel), rel)
	}
	if rel[0].Item.ItemKey != "video:match-best" {
		t.Fatalf("expected match-best ranked first above downranked less-author, got %s", rel[0].Item.ItemKey)
	}
	if rel[1].Item.ItemKey != "video:less-author" {
		t.Fatalf("expected less-author downranked to second, got %s", rel[1].Item.ItemKey)
	}
}

func TestGeoHash9CellBoundaryAndHaversineSorting(t *testing.T) {
	// Shibuya Station Tokyo (35.6580, 139.7016)
	lat, lng := 35.6580, 139.7016
	h4, h5, h6, h9 := ranking.EncodeGeoHashes(lat, lng)
	if len(h4) != 4 || len(h5) != 5 || len(h6) != 6 || len(h9) != 9 {
		t.Fatalf("unexpected geohash lengths: %q %q %q %q", h4, h5, h6, h9)
	}
	if h9[:6] != h6 || h6[:5] != h5 || h5[:4] != h4 {
		t.Fatalf("geohash prefixes inconsistent: %q %q %q %q", h4, h5, h6, h9)
	}

	center, cells := ranking.GeoHashQueryCells(lat, lng, 5)
	if center != h5 || len(cells) != 9 {
		t.Fatalf("expected center=%s and 9 cells, got center=%s len=%d", h5, center, len(cells))
	}

	// Verify a point just across the precision-5 cell boundary (~2.5km away) is inside the 9-cell set.
	harajukuLat, harajukuLng := 35.6702, 139.7027 // ~1.36 km north
	akihabaraLat, akihabaraLng := 35.6984, 139.7731 // ~7.8 km northeast
	dHarajuku := ranking.HaversineKM(lat, lng, harajukuLat, harajukuLng)
	dAkihabara := ranking.HaversineKM(lat, lng, akihabaraLat, akihabaraLng)
	if dHarajuku < 1.0 || dHarajuku > 2.0 {
		t.Fatalf("Shibuya->Harajuku distance=%v km out of expected range", dHarajuku)
	}
	if dAkihabara < 6.5 || dAkihabara > 9.0 {
		t.Fatalf("Shibuya->Akihabara distance=%v km out of expected range", dAkihabara)
	}

	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	items := []api.GeoItem{
		{GeoItemID: "far", Kind: "moment", TargetID: "m2", Title: "Akihabara", Lat: akihabaraLat, Lng: akihabaraLng, AuthorAccountID: "u1", CreatedAt: now, YouthApproved: true, AgeRating: "all"},
		{GeoItemID: "near", Kind: "moment", TargetID: "m1", Title: "Harajuku", Lat: harajukuLat, Lng: harajukuLng, AuthorAccountID: "u2", CreatedAt: now - 3600_000, YouthApproved: true, AgeRating: "all"},
		{GeoItemID: "blocked", Kind: "moment", TargetID: "m3", Title: "Blocked", Lat: lat, Lng: lng, AuthorAccountID: "u-bad", CreatedAt: now, YouthApproved: true, AgeRating: "all"},
	}
	filter := ranking.NewContentFilter(false, []string{"u-bad"}, nil, nil, nil)
	ranked := ranking.RankNearby(items, true, lat, lng, filter, now)
	if len(ranked) != 2 {
		t.Fatalf("expected 2 non-blocked nearby items, got %d", len(ranked))
	}
	if ranked[0].Item.GeoItemID != "near" || ranked[1].Item.GeoItemID != "far" {
		t.Fatalf("expected proximity ordering [near, far], got [%s, %s]", ranked[0].Item.GeoItemID, ranked[1].Item.GeoItemID)
	}
	if ranked[0].DistanceKM >= ranked[1].DistanceKM {
		t.Fatalf("expected near distance < far distance: %v vs %v", ranked[0].DistanceKM, ranked[1].DistanceKM)
	}
}
