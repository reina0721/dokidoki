package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/registry"
)

type fakeTagBlocking struct {
	blockedAuthors []string
	blockedTags    []float64
	blockedWord    string
}

func (f fakeTagBlocking) ForAccount(_ context.Context, viewer string) (BlockRuleSet, error) {
	authors := make([]*string, 0, len(f.blockedAuthors))
	for _, a := range f.blockedAuthors {
		v := a
		authors = append(authors, &v)
	}
	return BlockRuleSet{
		Viewer:  viewer,
		Authors: authors,
		Tags:    slices.Clone(f.blockedTags),
	}, nil
}

func (f fakeTagBlocking) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	if f.blockedWord == "" {
		return nil, nil
	}
	return func(s string) bool { return s == f.blockedWord }, nil
}

type spyTagResolver struct {
	expanded       map[int64][]int64
	cards          map[int64]ResolvedTagCard
	expandCalls    int
	lastExpandIDs  []int64
	lastIncludeSub bool
}

func (s *spyTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	return slices.Clone(ids), nil
}

func (s *spyTagResolver) ExpandQueryIDs(_ context.Context, ids []int64, includeChildren bool) ([]int64, error) {
	s.expandCalls++
	s.lastExpandIDs = slices.Clone(ids)
	s.lastIncludeSub = includeChildren
	out := make([]int64, 0, len(ids)*2)
	seen := map[int64]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
		for _, extra := range s.expanded[id] {
			if !seen[extra] {
				seen[extra] = true
				out = append(out, extra)
			}
		}
	}
	return out, nil
}

func (s *spyTagResolver) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	out := make(map[int64]ResolvedTagCard, len(ids))
	for _, id := range ids {
		if c, ok := s.cards[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

type spyPromotionInjector struct {
	slots    []PromotedSlot
	requests []PromotionRequest
}

func (s *spyPromotionInjector) SelectSlots(_ context.Context, req PromotionRequest) ([]PromotedSlot, error) {
	s.requests = append(s.requests, req)
	return slices.Clone(s.slots), nil
}

type spyEntitlements struct {
	vipByAccount map[string]bool
	calls        int
}

func (s *spyEntitlements) CheckWorkAccess(_ context.Context, _ entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	return entitlement.WorkAccessDecision{Allowed: true}, nil
}

func (s *spyEntitlements) GetPlaybackPolicy(_ context.Context, viewerAccountID, _, _ string) (entitlement.PlaybackPolicy, error) {
	s.calls++
	return entitlement.PlaybackPolicy{IsVIP: s.vipByAccount[viewerAccountID]}, nil
}

type complianceFakeGuard struct {
	p         access.Principal
	youthOnly bool
}

func (g complianceFakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

func (g complianceFakeGuard) EvaluateCompliance(_ context.Context, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, error) {
	return access.ComplianceDecision{Allowed: true, YouthOnly: g.youthOnly}, nil
}

func TestFeedPhase4TagBlockingAcrossAllKindsAndTagExpansion(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	st := &memFeedStore{watermarks: map[string]api.Watermark{}}
	// Inbox items: one blocked via Extra["tagIds"] ([]any float64 from JSON/BSON), one safe.
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindIllustration, ID: "ill-blocked-syn", Title: "Synonym Tagged Illustration",
		AuthorAccountID: "author-1", CreatedAt: 6000,
		Extra: map[string]any{"tagIds": []any{float64(11)}}, // 11 is expanded from blocked tag 10
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindIllustration, ID: "ill-keep", Title: "Clean Illustration",
		AuthorAccountID: "author-1", CreatedAt: 5000,
		Extra: map[string]any{"tagIds": []int64{99}},
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())

	srcs := registry.NewSources()
	// Non-video feed sources carrying blocked tags in Extra["tagIds"] and Tags (both ID & localized term).
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindQuestion, []content.FeedItem{
		{Kind: api.KindQuestion, ID: "q-blocked-term", Title: "Spoiler Question", AuthorAccountID: "author-1", CreatedAt: 4500, Tags: []string{"Spoiler"}},
		{Kind: api.KindQuestion, ID: "q-blocked-tagid-str", Title: "Numeric Tag Question", AuthorAccountID: "author-1", CreatedAt: 4200, Tags: []string{"tag:12"}},
		{Kind: api.KindQuestion, ID: "q-keep", Title: "Clean Question", AuthorAccountID: "author-1", CreatedAt: 4000, Tags: []string{"golang"}},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindEntry, []content.FeedItem{
		{Kind: api.KindEntry, ID: "ent-blocked-extra", Title: "Blocked Entry", AuthorAccountID: "author-1", CreatedAt: 3500, Extra: map[string]any{"tagIds": []int64{10}}},
		{Kind: api.KindEntry, ID: "ent-keep", Title: "Clean Wiki Entry", AuthorAccountID: "author-1", CreatedAt: 3000, Extra: map[string]any{"tagIds": []int64{77}}},
	}))

	tagResolver := &spyTagResolver{
		expanded: map[int64][]int64{10: {11, 12}},
		cards: map[int64]ResolvedTagCard{
			10: {TagID: 10, CanonicalTagID: 10, DisplayName: "Spoiler"},
		},
	}

	sealedSources := srcs.Seal()
	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"author-1"}},
		Sources:   sealedSources,
		Store:     st,
		Blocking:  fakeTagBlocking{blockedTags: []float64{10}},
		Tags:      tagResolver,
		Clock:     fixedClock{t: now},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 1}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Unified feed ?kind=all filters all tag-blocked non-video items via Extra["tagIds"] and Tags.
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=all&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed?kind=all status=%d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data []UnifiedFeedItem `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	gotIDs := make([]string, 0, len(env.Data))
	for _, it := range env.Data {
		gotIDs = append(gotIDs, it.ID)
	}
	wantIDs := []string{"illustration:ill-keep", "question:q-keep", "entry:ent-keep"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("expected non-blocked items %v, got %v", wantIDs, gotIDs)
	}
	if tagResolver.expandCalls == 0 || !slices.Equal(tagResolver.lastExpandIDs, []int64{10}) {
		t.Fatalf("expected ExpandQueryIDs([10]) call, got calls=%d ids=%v", tagResolver.expandCalls, tagResolver.lastExpandIDs)
	}

	// 2. Kind alias ?kind=wiki normalizes to "entry" and still filters blocked tags!
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=wiki&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed?kind=wiki status=%d body=%s", rec.Code, rec.Body.String())
	}
	env.Data = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data) != 1 || env.Data[0].ItemType != api.KindEntry || env.Data[0].ID != "entry:ent-keep" {
		t.Fatalf("expected single clean entry item, got %+v", env.Data)
	}

	// 3. Unread count also excludes tag-blocked non-video items (3 surviving items total).
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed/unread-count"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed/unread-count?kind=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed/unread-count status=%d body=%s", rec.Code, rec.Body.String())
	}
	var unreadEnv struct {
		Data FeedUnreadCountData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &unreadEnv); err != nil {
		t.Fatal(err)
	}
	if unreadEnv.Data.UnreadCount != 3 {
		t.Fatalf("expected unreadCount=3 excluding tag-blocked non-video items, got %+v", unreadEnv.Data)
	}

	// 4. Without tags.resolve@1 bound: raw numeric tag ID in Extra["tagIds"] and Tags is still blocked!
	routesNoResolver := fakeRoutes{}
	hNoResolver := Handlers{
		Following: fakeFollowing{ids: []string{"author-1"}},
		Sources:   sealedSources,
		Store:     st,
		Blocking:  fakeTagBlocking{blockedTags: []float64{10}},
		Clock:     fixedClock{t: now},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 1}},
		Responder: stubResponder{},
	}
	if err := hNoResolver.Register(routesNoResolver); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	routesNoResolver["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=entry&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed?kind=entry without tags.resolve status=%d body=%s", rec.Code, rec.Body.String())
	}
	env.Data = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data) != 1 || env.Data[0].ID != "entry:ent-keep" {
		t.Fatalf("expected raw tag ID 10 entry filtered without tags.resolve, got %+v", env.Data)
	}
}

func TestFeedPhase4PromotionInjectionPreservesOrganicCursorAndForwardsFlags(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	srcs := registry.NewSources()
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindIllustration, []content.FeedItem{
		{Kind: api.KindIllustration, ID: "ill-5", Title: "O1", AuthorAccountID: "author-1", CreatedAt: 5000},
		{Kind: api.KindIllustration, ID: "ill-2", Title: "O4", AuthorAccountID: "author-1", CreatedAt: 2000},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindManga, []content.FeedItem{
		{Kind: api.KindManga, ID: "mg-4", Title: "O2", AuthorAccountID: "author-1", CreatedAt: 4000},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindPhoto, []content.FeedItem{
		{Kind: api.KindPhoto, ID: "ph-3", Title: "O3", AuthorAccountID: "author-1", CreatedAt: 3000},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindEntry, []content.FeedItem{
		{Kind: api.KindEntry, ID: "en-1", Title: "O5", AuthorAccountID: "author-1", CreatedAt: 1000},
	}))

	promos := &spyPromotionInjector{
		slots: []PromotedSlot{
			{
				InsertIndex:     1,
				CampaignID:      "camp-1",
				CreativeID:      "cr-1",
				AdvertiserUID:   777,
				TargetKind:      "article",
				TargetID:        "art-promo",
				Title:           "Sponsored Feature",
				Summary:         "Try our studio tools",
				CoverURL:        "https://cdn.example/promo.webp",
				LandingURL:      "https://example.com/promo",
				Badge:           "sponsored",
				DisclosureText:  "Sponsored",
				ImpressionToken: "imp-tok-1",
			},
		},
	}
	ent := &spyEntitlements{vipByAccount: map[string]bool{"viewer-vip": true}}
	tagRes := &spyTagResolver{
		cards: map[int64]ResolvedTagCard{
			88: {TagID: 88, CanonicalTagID: 88, DisplayName: "AdsBlockTag"},
		},
	}

	routes := fakeRoutes{}
	h := Handlers{
		Following:    fakeFollowing{ids: []string{"author-1"}},
		Sources:      srcs.Seal(),
		Videos:       fakeVideos{},
		Blocking:     fakeTagBlocking{blockedAuthors: []string{"adv-blocked"}, blockedTags: []float64{88}},
		Tags:         tagRes,
		Promotions:   promos,
		Entitlements: ent,
		Clock:        fixedClock{t: now},
		Guard:        complianceFakeGuard{p: access.Principal{AccountID: "viewer-vip", UID: 42}, youthOnly: true},
		Responder:    stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// Traverse all 3 pages (limit=2) with promo injected at index 1 on each page.
	var collectedOrganic []string
	var promoPages int
	cursor := ""
	for page := 1; page <= 4; page++ {
		q := "/api/v1/feed?kind=all&limit=2"
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		rec := httptest.NewRecorder()
		routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, q, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d status=%d body=%s", page, rec.Code, rec.Body.String())
		}
		var env struct {
			Data []UnifiedFeedItem `json:"data"`
			Meta *transport.Meta   `json:"meta"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		// Verify sponsored slot spliced at index 1 without disturbing organic items.
		hasPromo := false
		for idx, it := range env.Data {
			if it.Sponsored != nil {
				hasPromo = true
				if idx != 1 {
					t.Fatalf("page %d expected promo at index 1, got index %d", page, idx)
				}
				if !it.Sponsored.IsSponsored || it.Sponsored.CampaignID != "camp-1" ||
					it.Sponsored.CreativeID != "cr-1" || it.Sponsored.Badge != "sponsored" ||
					it.Sponsored.DisclosureText != "Sponsored" || it.Sponsored.ImpressionToken != "imp-tok-1" ||
					it.Sponsored.LandingURL != "https://example.com/promo" {
					t.Fatalf("page %d unexpected sponsored payload: %+v", page, it.Sponsored)
				}
				continue
			}
			collectedOrganic = append(collectedOrganic, it.ID)
		}
		if hasPromo {
			promoPages++
		}
		if env.Meta == nil || env.Meta.Page == nil || !env.Meta.Page.HasMore {
			break
		}
		cursor = env.Meta.Page.NextCursor
	}

	wantOrganic := []string{
		"illustration:ill-5",
		"manga:mg-4",
		"photo:ph-3",
		"illustration:ill-2",
		"v:00000000000000000042",
		"entry:en-1",
	}
	if !slices.Equal(collectedOrganic, wantOrganic) {
		t.Fatalf("organic pagination drifted under promo injection:\ngot:  %v\nwant: %v", collectedOrganic, wantOrganic)
	}
	if promoPages != 3 {
		t.Fatalf("expected promos injected across 3 pages, got %d", promoPages)
	}

	// Verify SelectSlots received Surface, VIP, YouthOnly, BlockedAuthors, BlockedTags, and exact OrganicKeys!
	if len(promos.requests) != 3 {
		t.Fatalf("expected 3 SelectSlots calls, got %d", len(promos.requests))
	}
	req1 := promos.requests[0]
	if req1.Surface != "following_feed" || req1.ViewerAccountID != "viewer-vip" || req1.Kind != "" {
		t.Fatalf("unexpected surface/viewer/kind: %+v", req1)
	}
	if !req1.YouthOnly || !req1.ViewerIsVIP {
		t.Fatalf("expected YouthOnly=true and ViewerIsVIP=true forwarded, got %+v", req1)
	}
	if !slices.Equal(req1.OrganicKeys, []string{"illustration:ill-5", "manga:mg-4"}) {
		t.Fatalf("unexpected page 1 OrganicKeys: %v", req1.OrganicKeys)
	}
	if !slices.Contains(req1.BlockedAuthors, "adv-blocked") {
		t.Fatalf("expected blocked author forwarded, got %v", req1.BlockedAuthors)
	}
	if !slices.Contains(req1.BlockedTags, "88") || !slices.Contains(req1.BlockedTags, "AdsBlockTag") {
		t.Fatalf("expected blocked tag ID and resolved display name forwarded, got %v", req1.BlockedTags)
	}

	// Legacy video-only response structure remains intact (flat []FeedVideoData, no sponsored envelope).
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=video&limit=5", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("legacy video feed failed: %d %s", rec.Code, rec.Body.String())
	}
	var legacyEnv struct {
		Data []FeedVideoData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &legacyEnv); err != nil {
		t.Fatal(err)
	}
	if len(legacyEnv.Data) != 1 || legacyEnv.Data[0].VideoID != 42 {
		t.Fatalf("unexpected legacy video feed payload: %+v", legacyEnv.Data)
	}
}
