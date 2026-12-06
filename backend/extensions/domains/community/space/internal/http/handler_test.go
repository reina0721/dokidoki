package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/space/internal/registry"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	viewer   *access.Principal
	decision access.ComplianceDecision
}

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.viewer)
	}
}

func (g fakeGuard) EvaluateCompliance(_ context.Context, principal *access.Principal, _ string, _ bool) (access.ComplianceDecision, error) {
	if g.decision.Code != "" || !g.decision.Allowed {
		return g.decision, nil
	}
	return access.ComplianceDecision{Allowed: true, YouthOnly: principal != nil && principal.YouthMode}, nil
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test recorder write never needs retry handling.
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data}) // Test recorder write never needs retry handling.
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}}) // Test recorder write never needs retry handling.
}
func (stubResponder) Decode(_ http.ResponseWriter, _ *http.Request, _ any) bool { return false }

type fakeAccounts struct {
	byUID map[int64]AccountSummary
}

func (a fakeAccounts) ByAccountID(context.Context, string) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := a.byUID[uid]
	return v, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(context.Context, []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (a fakeAccounts) BatchByUIDs(context.Context, []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

type fakePrivacy struct {
	byAccount map[string]InteractionPrivacy
}

func (p fakePrivacy) InteractionPrivacy(_ context.Context, accountID string) (InteractionPrivacy, error) {
	return p.byAccount[accountID], nil
}

type fakeBlocking struct {
	blocked bool
}

func (b fakeBlocking) BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error) {
	return b.blocked, false, false, nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func makeProvider(kind string, works []content.WorkSummary) content.SpaceProvider {
	filter := func(q content.SpaceQuery) []content.WorkSummary {
		var out []content.WorkSummary
		for _, w := range works {
			if w.AuthorAccountID != q.AuthorAccountID {
				continue
			}
			if q.MinCreatedAt > 0 && w.CreatedAt < q.MinCreatedAt {
				continue
			}
			if q.YouthOnly && !w.YouthApproved {
				continue
			}
			if q.Query != "" && !strings.Contains(strings.ToLower(w.Title), strings.ToLower(q.Query)) {
				continue
			}
			out = append(out, w)
		}
		return out
	}
	return content.SpaceProvider{
		Kind: kind,
		CountWorks: func(_ context.Context, q content.SpaceQuery) (int64, error) {
			return int64(len(filter(q))), nil
		},
		ListWorks: func(_ context.Context, q content.SpaceQuery) ([]content.WorkSummary, bool, error) {
			items := filter(q)
			return items, false, nil
		},
	}
}

func TestSpaceKWayMergePaginationPrivacyRobotsYouthAndBlocking(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	p := registry.NewProviders()
	if err := p.AddSpaceProvider(makeProvider("video", []content.WorkSummary{
		{Kind: "video", ID: "v-3", Title: "Recent Go Tour", AuthorAccountID: "owner-1", AuthorUID: 100, YouthApproved: true, Popularity: 50, CreatedAt: now.Add(-2 * time.Hour).UnixMilli()},
		{Kind: "video", ID: "v-2", Title: "Older Go Deep Dive", AuthorAccountID: "owner-1", AuthorUID: 100, YouthApproved: false, Popularity: 200, CreatedAt: now.Add(-24 * time.Hour).UnixMilli()},
		{Kind: "video", ID: "v-1", Title: "Ancient Archive", AuthorAccountID: "owner-1", AuthorUID: 100, YouthApproved: true, Popularity: 999, CreatedAt: now.Add(-10 * 24 * time.Hour).UnixMilli()},
	})); err != nil {
		t.Fatal(err)
	}
	if err := p.AddSpaceProvider(makeProvider("moment", []content.WorkSummary{
		{Kind: "moment", ID: "m-2", Title: "Go Snapshot", AuthorAccountID: "owner-1", AuthorUID: 100, YouthApproved: true, Popularity: 80, CreatedAt: now.Add(-6 * time.Hour).UnixMilli()},
		{Kind: "moment", ID: "m-1", Title: "Tie Timestamp Note", AuthorAccountID: "owner-1", AuthorUID: 100, YouthApproved: true, Popularity: 50, CreatedAt: now.Add(-2 * time.Hour).UnixMilli()},
	})); err != nil {
		t.Fatal(err)
	}
	reg := p.Seal()

	accounts := fakeAccounts{byUID: map[int64]AccountSummary{
		100: {AccountID: "owner-1", UID: 100},
	}}
	privacy := fakePrivacy{byAccount: map[string]InteractionPrivacy{
		"owner-1": {
			TimelineRange:          "3d",
			DisallowSearchIndexing: true,
			DisallowAICrawling:     true,
		},
	}}

	// 1. Visitor sees 3d timeline cutoff (v-1 excluded), X-Robots-Tag emitted, deterministic K-way merge + cursor pagination!
	routes := fakeRoutes{}
	h := Handlers{
		Providers: reg,
		Accounts:  accounts,
		Guard:     fakeGuard{viewer: &access.Principal{AccountID: "viewer-2", UID: 200}, decision: access.ComplianceDecision{Allowed: true}},
		Responder: stubResponder{},
		Privacy:   privacy,
		Clock:     fixedClock{t: now},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	handler := routes["GET /api/v1/users/{uid}/works"].Handle

	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/users/100/works?tab=all&sort=latest&limit=2", nil)
	req1.SetPathValue("uid", "100")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("page 1 status=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if gotRobots := rec1.Header().Get("X-Robots-Tag"); gotRobots != "noindex, nofollow, noai, noimageai" {
		t.Fatalf("unexpected X-Robots-Tag: %q", gotRobots)
	}
	var resp1 struct {
		Data SpaceWorksData `json:"data"`
		Meta transport.Meta `json:"meta"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &resp1); err != nil {
		t.Fatal(err)
	}
	if resp1.Data.TabCounts["all"] != 4 || resp1.Data.TabCounts["video"] != 2 || resp1.Data.TabCounts["moment"] != 2 {
		t.Fatalf("expected 3d cutoff tabCounts all=4 video=2 moment=2, got %+v", resp1.Data.TabCounts)
	}
	if len(resp1.Data.Items) != 2 || resp1.Data.Items[0].ID != "v-3" || resp1.Data.Items[1].ID != "m-1" {
		t.Fatalf("expected tie-broken order [v-3, m-1], got %+v", resp1.Data.Items)
	}
	if resp1.Meta.Page == nil || !resp1.Meta.Page.HasMore || resp1.Meta.Page.NextCursor == "" {
		t.Fatalf("expected hasMore=true with nextCursor, got %+v", resp1.Meta.Page)
	}

	// Page 2 using nextCursor gets [m-2, v-2] with hasMore=false.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/users/100/works?tab=all&sort=latest&limit=2&cursor="+resp1.Meta.Page.NextCursor, nil)
	req2.SetPathValue("uid", "100")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	var resp2 struct {
		Data SpaceWorksData `json:"data"`
		Meta transport.Meta `json:"meta"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &resp2); err != nil {
		t.Fatal(err)
	}
	if len(resp2.Data.Items) != 2 || resp2.Data.Items[0].ID != "m-2" || resp2.Data.Items[1].ID != "v-2" || resp2.Meta.Page.HasMore {
		t.Fatalf("unexpected page 2: items=%+v meta=%+v", resp2.Data.Items, resp2.Meta.Page)
	}

	// 2. Owner bypasses timelineRange (sees all 5 works including ancient v-1) + popular sort puts v-1 first!
	ownerRoutes := fakeRoutes{}
	hOwner := h
	hOwner.Guard = fakeGuard{viewer: &access.Principal{AccountID: "owner-1", UID: 100}, decision: access.ComplianceDecision{Allowed: true}}
	if err := hOwner.Register(ownerRoutes); err != nil {
		t.Fatal(err)
	}
	reqOwner := httptest.NewRequest(http.MethodGet, "/api/v1/users/100/works?tab=video&sort=popular", nil)
	reqOwner.SetPathValue("uid", "100")
	recOwner := httptest.NewRecorder()
	ownerRoutes["GET /api/v1/users/{uid}/works"].Handle.ServeHTTP(recOwner, reqOwner)
	var respOwner struct {
		Data SpaceWorksData `json:"data"`
	}
	if err := json.Unmarshal(recOwner.Body.Bytes(), &respOwner); err != nil {
		t.Fatal(err)
	}
	if respOwner.Data.TabCounts["video"] != 3 || len(respOwner.Data.Items) != 3 || respOwner.Data.Items[0].ID != "v-1" {
		t.Fatalf("expected owner to see all 3 videos sorted by popularity (v-1 first), got %+v", respOwner.Data)
	}

	// 3. Youth mode filters out non-YouthApproved work (v-2 excluded).
	youthRoutes := fakeRoutes{}
	hYouth := h
	hYouth.Guard = fakeGuard{viewer: &access.Principal{AccountID: "youth-1", UID: 300, YouthMode: true}, decision: access.ComplianceDecision{Allowed: true, YouthOnly: true}}
	if err := hYouth.Register(youthRoutes); err != nil {
		t.Fatal(err)
	}
	reqYouth := httptest.NewRequest(http.MethodGet, "/api/v1/users/100/works?tab=all&q=Go", nil)
	reqYouth.SetPathValue("uid", "100")
	recYouth := httptest.NewRecorder()
	youthRoutes["GET /api/v1/users/{uid}/works"].Handle.ServeHTTP(recYouth, reqYouth)
	var respYouth struct {
		Data SpaceWorksData `json:"data"`
	}
	if err := json.Unmarshal(recYouth.Body.Bytes(), &respYouth); err != nil {
		t.Fatal(err)
	}
	if len(respYouth.Data.Items) != 2 || respYouth.Data.Items[0].ID != "v-3" || respYouth.Data.Items[1].ID != "m-2" {
		t.Fatalf("expected youth-approved Go works [v-3, m-2], got %+v", respYouth.Data.Items)
	}

	// 4. Blocking relation returns localized zh-Hans 403.
	blockedRoutes := fakeRoutes{}
	hBlocked := h
	hBlocked.Blocking = fakeBlocking{blocked: true}
	if err := hBlocked.Register(blockedRoutes); err != nil {
		t.Fatal(err)
	}
	reqBlocked := httptest.NewRequest(http.MethodGet, "/api/v1/users/100/works", nil)
	reqBlocked.SetPathValue("uid", "100")
	reqBlocked = reqBlocked.WithContext(transport.WithAcceptedLocales(reqBlocked.Context(), []string{"zh-Hans"}))
	recBlocked := httptest.NewRecorder()
	blockedRoutes["GET /api/v1/users/{uid}/works"].Handle.ServeHTTP(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusForbidden || recBlocked.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(recBlocked.Body.String(), `"space.user_blocked"`) {
		t.Fatalf("unexpected blocked response: %d %s %s", recBlocked.Code, recBlocked.Header().Get("Content-Language"), recBlocked.Body.String())
	}
}
