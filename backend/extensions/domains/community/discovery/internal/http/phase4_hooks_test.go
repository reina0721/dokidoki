package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/http"
)

type phase4ContentPolicy struct {
	blockedAuthors map[string][]string
	blockedTags    map[string][]float64
}

func (p phase4ContentPolicy) ForAccount(_ context.Context, accountID string) (httpapi.BlockRuleSet, error) {
	var authors []*string
	for _, a := range p.blockedAuthors[accountID] {
		s := a
		authors = append(authors, &s)
	}
	return httpapi.BlockRuleSet{
		Viewer:  accountID,
		Authors: authors,
		Tags:    slices.Clone(p.blockedTags[accountID]),
	}, nil
}

func (p phase4ContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

type phase4TagResolver struct {
	expanded    map[int64][]int64
	cards       map[int64]httpapi.ResolvedTagCard
	expandCalls int
}

func (r *phase4TagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	return slices.Clone(ids), nil
}

func (r *phase4TagResolver) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	r.expandCalls++
	out := make([]int64, 0, len(ids)*2)
	seen := map[int64]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
		for _, extra := range r.expanded[id] {
			if !seen[extra] {
				seen[extra] = true
				out = append(out, extra)
			}
		}
	}
	return out, nil
}

func (r *phase4TagResolver) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]httpapi.ResolvedTagCard, error) {
	out := make(map[int64]httpapi.ResolvedTagCard, len(ids))
	for _, id := range ids {
		if c, ok := r.cards[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

type phase4PromotionInjector struct {
	slots    []httpapi.PromotedSlot
	requests []httpapi.PromotionRequest
}

func (p *phase4PromotionInjector) SelectSlots(_ context.Context, req httpapi.PromotionRequest) ([]httpapi.PromotedSlot, error) {
	p.requests = append(p.requests, req)
	return slices.Clone(p.slots), nil
}

type phase4Entitlements struct {
	vipByAccount map[string]bool
}

func (e phase4Entitlements) CheckWorkAccess(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	return entitlement.WorkAccessDecision{Allowed: true}, nil
}

func (e phase4Entitlements) GetPlaybackPolicy(_ context.Context, viewerAccountID, _, _ string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{IsVIP: e.vipByAccount[viewerAccountID]}, nil
}

func newPhase4Env(
	t *testing.T,
	policy httpapi.ContentPolicy,
	tags httpapi.TagResolver,
	promos httpapi.FeedPromotionInjector,
	ent entitlement.Evaluator,
) *testEnv {
	t.Helper()
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	env := &testEnv{
		store: newMemStore(),
		guard: &fakeGuard{perms: map[string]bool{}},
		audit: &spyAudit{},
		cache: &memCacheFactory{},
		prefs: &fakePrefs{noRelated: map[string]bool{}, interestTags: map[string][]string{}},
		cfg:   &stubRuntimeCfg{raw: []byte(`{"authorScatterWindow":1,"coldStartSharePercent":0}`)},
		now:   now,
		mux:   http.NewServeMux(),
	}
	h := httpapi.Handlers{
		Store:         env.store,
		Guard:         env.guard,
		Responder:     testResponder{},
		RuntimeCfg:    env.cfg,
		HotCache:      env.cache,
		ContentPolicy: policy,
		Tags:          tags,
		Promotions:    promos,
		Entitlements:  ent,
		Preferences:   env.prefs,
		Audit:         env.audit,
		Clock:         fixedClock{t: now},
	}
	if err := h.Register(routeMux{mux: env.mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	return env
}

func TestDiscoveryPhase4BlockedTagsFilterForYouWithAndWithoutTagResolver(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).UnixMilli()
	seedItems := func(st *memStore) {
		for _, it := range []api.DiscoveryItem{
			{ItemKey: "article:a-raw-id", Kind: "article", TargetID: "a-raw-id", Title: "Raw Tag ID", AuthorAccountID: "author-1", Tags: []string{"42"}, Status: "active", AgeRating: "all", YouthApproved: true, Views: 500, PublishedAt: now - 1000},
			{ItemKey: "article:a-prefixed-id", Kind: "article", TargetID: "a-prefixed-id", Title: "Prefixed Tag ID", AuthorAccountID: "author-2", Tags: []string{"tag:43"}, Status: "active", AgeRating: "all", YouthApproved: true, Views: 450, PublishedAt: now - 2000},
			{ItemKey: "article:a-localized", Kind: "article", TargetID: "a-localized", Title: "Localized Spoiler", AuthorAccountID: "author-3", Tags: []string{"Spoiler"}, Status: "active", AgeRating: "all", YouthApproved: true, Views: 400, PublishedAt: now - 3000},
			{ItemKey: "article:a-clean", Kind: "article", TargetID: "a-clean", Title: "Safe Tutorial", AuthorAccountID: "author-4", Tags: []string{"golang"}, Status: "active", AgeRating: "all", YouthApproved: true, Views: 300, PublishedAt: now - 4000},
		} {
			_, _ = st.UpsertItem(context.Background(), it)
		}
	}

	policy := phase4ContentPolicy{
		blockedTags: map[string][]float64{"viewer-1": {42}},
	}

	// 1. Without tags.resolve@1 bound: raw tag ID "42" is still blocked cleanly.
	envNoTags := newPhase4Env(t, policy, nil, nil, nil)
	seedItems(envNoTags.store)
	envNoTags.guard.principal = &access.Principal{AccountID: "viewer-1", UID: 1}
	res := envNoTags.do(http.MethodGet, "/api/v1/discovery/for-you?limit=10", nil, nil)
	if res.Code != http.StatusOK {
		t.Fatalf("for-you without tags.resolve status=%d body=%s", res.Code, res.Body.String())
	}
	var env1 struct {
		Data []httpapi.ForYouEntryDTO `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &env1); err != nil {
		t.Fatal(err)
	}
	for _, it := range env1.Data {
		if it.TargetID == "a-raw-id" {
			t.Fatalf("expected raw tag ID 42 item to be blocked without tags.resolve, got %+v", env1.Data)
		}
	}

	// 2. With tags.resolve@1 bound: expands 42 -> [42, 43] and resolves localized "Spoiler", filtering all 3 blocked items!
	resolver := &phase4TagResolver{
		expanded: map[int64][]int64{42: {43}},
		cards: map[int64]httpapi.ResolvedTagCard{
			42: {TagID: 42, CanonicalTagID: 42, DisplayName: "Spoiler"},
		},
	}
	envWithTags := newPhase4Env(t, policy, resolver, nil, nil)
	seedItems(envWithTags.store)
	envWithTags.guard.principal = &access.Principal{AccountID: "viewer-1", UID: 1}
	res2 := envWithTags.do(http.MethodGet, "/api/v1/discovery/for-you?limit=10", nil, nil)
	if res2.Code != http.StatusOK {
		t.Fatalf("for-you with tags.resolve status=%d body=%s", res2.Code, res2.Body.String())
	}
	var env2 struct {
		Data []httpapi.ForYouEntryDTO `json:"data"`
	}
	if err := json.Unmarshal(res2.Body.Bytes(), &env2); err != nil {
		t.Fatal(err)
	}
	if len(env2.Data) != 1 || env2.Data[0].TargetID != "a-clean" {
		t.Fatalf("expected only a-clean after expanded+localized tag blocking, got %+v", env2.Data)
	}
	if resolver.expandCalls == 0 {
		t.Fatal("expected tags.resolve ExpandQueryIDs to be invoked")
	}
}

func TestDiscoveryPhase4PromotionInjectionPreservesOrganicCursorAndForwardsFlags(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC).UnixMilli()
	promos := &phase4PromotionInjector{
		slots: []httpapi.PromotedSlot{
			{
				InsertIndex:     1,
				CampaignID:      "camp-fy-1",
				CreativeID:      "cr-fy-1",
				AdvertiserUID:   9001,
				TargetKind:      "video",
				TargetID:        "vid-promo",
				Title:           "Promoted Discovery Card",
				Summary:         "Featured creator campaign",
				CoverURL:        "https://cdn.example/fy-promo.webp",
				LandingURL:      "https://example.com/fy-promo",
				Badge:           "promoted",
				DisclosureText:  "Promoted content",
				ImpressionToken: "fy-imp-tok-1",
			},
		},
	}
	policy := phase4ContentPolicy{
		blockedAuthors: map[string][]string{"viewer-vip": {"adv-bad"}},
		blockedTags:    map[string][]float64{"viewer-vip": {55}},
	}
	resolver := &phase4TagResolver{
		cards: map[int64]httpapi.ResolvedTagCard{
			55: {TagID: 55, CanonicalTagID: 55, DisplayName: "BlockedTagTerm"},
		},
	}
	ent := phase4Entitlements{vipByAccount: map[string]bool{"viewer-vip": true}}

	env := newPhase4Env(t, policy, resolver, promos, ent)
	// Seed 5 distinct organic items in partition "anime", kind "video", ordered deterministically by views.
	for i := 0; i < 5; i++ {
		id := "v-" + string(rune('1'+i))
		_, _ = env.store.UpsertItem(context.Background(), api.DiscoveryItem{
			ItemKey:         "video:" + id,
			Kind:            "video",
			TargetID:        id,
			Title:           "Organic " + id,
			AuthorAccountID: "creator-" + id,
			AuthorUID:       int64(100 + i),
			Partition:       "anime",
			Tags:            []string{"anime"},
			Status:          "active",
			AgeRating:       "all",
			YouthApproved:   true,
			Views:           int64((5 - i) * 1000),
			Likes:           int64((5 - i) * 100),
			PublishedAt:     now - int64(i+1)*3600_000,
		})
	}

	// 1. Anonymous pagination across 3 pages (limit=2) with promo spliced at index 1 on each page.
	// CRITICAL: nextCursor offset must count ONLY organic items (0 -> 2 -> 4), zero skipped/duplicated organic items!
	var organicSeen []string
	cursor := ""
	var observedOffsets []int
	for page := 1; page <= 4; page++ {
		path := "/api/v1/discovery/for-you?partition=anime&kind=video&limit=2"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		res := env.do(http.MethodGet, path, nil, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("page %d status=%d body=%s", page, res.Code, res.Body.String())
		}
		var out struct {
			Data []httpapi.ForYouEntryDTO `json:"data"`
			Meta *transport.Meta          `json:"meta"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		promoIdx := -1
		for idx, it := range out.Data {
			if it.Sponsored != nil {
				promoIdx = idx
				if !it.Sponsored.IsSponsored || it.Sponsored.Badge != "promoted" ||
					it.Sponsored.DisclosureText != "Promoted content" ||
					it.Sponsored.CampaignID != "camp-fy-1" || it.Sponsored.CreativeID != "cr-fy-1" ||
					it.Sponsored.ImpressionToken != "fy-imp-tok-1" ||
					it.Sponsored.LandingURL != "https://example.com/fy-promo" {
					t.Fatalf("page %d unexpected sponsored info: %+v", page, it.Sponsored)
				}
				continue
			}
			organicSeen = append(organicSeen, it.ItemKey)
		}
		if promoIdx != 1 {
			t.Fatalf("page %d expected promoted slot at index 1, got %d (len=%d)", page, promoIdx, len(out.Data))
		}
		if out.Meta == nil || out.Meta.Page == nil || !out.Meta.Page.HasMore {
			break
		}
		var decoded struct {
			Offset int `json:"o"`
		}
		if err := transport.DecodeCursor(out.Meta.Page.NextCursor, &decoded); err != nil {
			t.Fatalf("decode nextCursor: %v", err)
		}
		observedOffsets = append(observedOffsets, decoded.Offset)
		cursor = out.Meta.Page.NextCursor
	}

	wantOrganic := []string{"video:v-1", "video:v-2", "video:v-3", "video:v-4", "video:v-5"}
	if !slices.Equal(organicSeen, wantOrganic) {
		t.Fatalf("organic pagination drifted under promo injection:\ngot:  %v\nwant: %v", organicSeen, wantOrganic)
	}
	if !slices.Equal(observedOffsets, []int{2, 4}) {
		t.Fatalf("expected strictly organic cursor offsets [2, 4], got %v", observedOffsets)
	}
	if len(promos.requests) != 3 || promos.requests[1].PageOffset != 2 || promos.requests[2].PageOffset != 4 {
		t.Fatalf("expected PageOffset progression 0, 2, 4 in SelectSlots requests, got %+v", promos.requests)
	}

	// 2. Authenticated youth + VIP viewer with negative feedback & block policy: verify all flags forwarded to SelectSlots.
	promos.requests = nil
	env.guard.principal = &access.Principal{AccountID: "viewer-vip", UID: 500, YouthMode: true}
	_, _ = env.store.CreateNegativeSignal(context.Background(), api.NegativeSignal{
		AccountID: "viewer-vip", Action: api.FeedbackNotInterested, TargetKind: "video", TargetID: "v-5",
	})
	_, _ = env.store.CreateNegativeSignal(context.Background(), api.NegativeSignal{
		AccountID: "viewer-vip", Action: api.FeedbackBlockTopic, Topic: "drama",
	})

	resAuth := env.do(http.MethodGet, "/api/v1/discovery/for-you?partition=anime&kind=video&limit=3", nil, nil)
	if resAuth.Code != http.StatusOK {
		t.Fatalf("authenticated for-you status=%d body=%s", resAuth.Code, resAuth.Body.String())
	}
	if len(promos.requests) != 1 {
		t.Fatalf("expected 1 SelectSlots call for authenticated viewer, got %d", len(promos.requests))
	}
	req := promos.requests[0]
	if req.Surface != "for_you" || req.ViewerAccountID != "viewer-vip" || req.Partition != "anime" || req.Kind != "video" {
		t.Fatalf("unexpected surface/viewer/partition/kind: %+v", req)
	}
	if !req.YouthOnly || !req.ViewerIsVIP {
		t.Fatalf("expected YouthOnly=true and ViewerIsVIP=true forwarded, got %+v", req)
	}
	if req.PageLimit != 3 || req.PageOffset != 0 || len(req.OrganicKeys) != 3 {
		t.Fatalf("unexpected page/organic keys: %+v", req)
	}
	if !slices.Contains(req.BlockedAuthors, "adv-bad") {
		t.Fatalf("expected BlockedAuthors to include adv-bad, got %v", req.BlockedAuthors)
	}
	if !slices.Contains(req.BlockedTags, "55") || !slices.Contains(req.BlockedTags, "blockedtagterm") {
		t.Fatalf("expected BlockedTags to include 55 and resolved localized term, got %v", req.BlockedTags)
	}
	if !slices.Contains(req.BlockedTopics, "drama") {
		t.Fatalf("expected BlockedTopics to include drama, got %v", req.BlockedTopics)
	}
	if !slices.Contains(req.ExcludedKeys, "video:v-5") {
		t.Fatalf("expected ExcludedKeys to include video:v-5, got %v", req.ExcludedKeys)
	}
}
