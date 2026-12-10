package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu       sync.RWMutex
	viewer   *access.Principal
	permOK   bool
	decision access.ComplianceDecision
}

func (g *fakeGuard) setViewer(p *access.Principal) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		next(w, r, v)
	}
}

func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *v)
	}
}

func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.mu.RLock()
		v := g.viewer
		ok := g.permOK
		g.mu.RUnlock()
		if v == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next(w, r, *v)
	}
}

func (g *fakeGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, principal *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	if g.decision.Code != "" {
		return g.decision, g.decision.Allowed
	}
	return access.ComplianceDecision{Allowed: true, YouthOnly: principal != nil && principal.YouthMode}, true
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	// Test recorder write never needs retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// Test recorder write never needs retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	// Test recorder write never needs retry handling.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details}})
}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeEmbedLookup struct {
	cards map[string]content.EmbedCard
}

func (f fakeEmbedLookup) BatchResolveEmbeds(_ context.Context, _ string, refs []content.EmbedRef) (map[string]content.EmbedCard, error) {
	out := make(map[string]content.EmbedCard, len(refs))
	for _, ref := range refs {
		k := ref.Kind + ":" + ref.ID
		if c, ok := f.cards[k]; ok {
			out[k] = c
		} else {
			out[k] = content.EmbedCard{Kind: ref.Kind, ID: ref.ID, Available: false, Reason: "not_found"}
		}
	}
	return out, nil
}

type fakePrivacy struct {
	byAccount map[string]InteractionPrivacy
}

func (p fakePrivacy) InteractionPrivacy(_ context.Context, accountID string) (InteractionPrivacy, error) {
	return p.byAccount[accountID], nil
}

type fakeFollowing struct {
	pairs map[string]bool
}

func (f fakeFollowing) IsFollowing(_ context.Context, viewer, author string) (bool, error) {
	return f.pairs[viewer+"->"+author], nil
}

type fakePurposeUpload struct{}

func (fakePurposeUpload) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	return DirectUploadGrant{
		AssetKey:  purpose + "-" + owner + "-asset",
		UploadURL: "https://upload.example.test/put",
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": "image/webp"},
		ExpiresAt: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).UnixMilli(),
	}, nil
}

type fakePeer struct{}

func (fakePeer) ClientIP(_ *http.Request) (netip.Addr, bool) {
	return netip.MustParseAddr("203.0.113.10"), true
}
func (fakePeer) SanitizeIP(addr netip.Addr) string { return geoip.SanitizeAddr(addr) }

type fakeGeoIP struct{}

func (fakeGeoIP) LookupIP(_ context.Context, _ netip.Addr, _ []string) (geoip.Location, bool, error) {
	return geoip.Location{CountryCode: "JP", RegionName: "Tokyo"}, true, nil
}

type spyAudit struct {
	events []audit.Event
}

func (s *spyAudit) Record(_ context.Context, e audit.Event) error {
	s.events = append(s.events, e)
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestArticlesHTTPWorkflowEndToEnd(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.articles", store.Schema())
	st := &store.ArticleStore{Store: ds}

	guard := &fakeGuard{permOK: true}
	auditSpy := &spyAudit{}
	now := time.Date(2026, 12, 6, 11, 0, 0, 0, time.UTC)

	h := Handlers{
		Store:         st,
		Richtext:      richtext.New(),
		Guard:         guard,
		Responder:     stubResponder{},
		Privacy:       fakePrivacy{byAccount: map[string]InteractionPrivacy{"author-1": {DisallowSearchIndexing: true, DisallowAICrawling: true}}},
		Following:     fakeFollowing{pairs: map[string]bool{"follower-3->author-1": true}},
		PurposeUpload: fakePurposeUpload{},
		EmbedLookup: fakeEmbedLookup{cards: map[string]content.EmbedCard{
			"video:vid-42": {Kind: "video", ID: "vid-42", Title: "Demo Video", Available: true},
		}},
		PeerExtractor: fakePeer{},
		GeoIP:         fakeGeoIP{},
		Audit:         auditSpy,
		Clock:         fixedClock{t: now},
	}

	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if len(routes) != 29 {
		t.Fatalf("expected 29 registered routes, got %d", len(routes))
	}

	author := &access.Principal{AccountID: "author-1", UID: 1001}
	reader := &access.Principal{AccountID: "reader-2", UID: 2002}
	admin := &access.Principal{AccountID: "admin-9", UID: 9009}

	doJSON := func(routeID, method, target string, pathVals map[string]string, body any, locales []string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, target, &buf)
		for k, v := range pathVals {
			req.SetPathValue(k, v)
		}
		if len(locales) > 0 {
			req = req.WithContext(transport.WithAcceptedLocales(req.Context(), locales))
		}
		rec := httptest.NewRecorder()
		routes[routeID].Handle.ServeHTTP(rec, req)
		return rec
	}

	// 1. Image upload session (valid + invalid purpose localized in zh-Hans).
	guard.setViewer(author)
	rec := doJSON("POST /api/v1/articles/image-upload-sessions", http.MethodPost, "/api/v1/articles/image-upload-sessions", nil, map[string]any{
		"purpose":     "article-cover",
		"contentType": "image/webp",
	}, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"article-cover-author-1-asset"`) {
		t.Fatalf("upload session failed: %d %s", rec.Code, rec.Body.String())
	}
	recBadPurpose := doJSON("POST /api/v1/articles/image-upload-sessions", http.MethodPost, "/api/v1/articles/image-upload-sessions", nil, map[string]any{
		"purpose": "avatar",
	}, []string{"zh-Hans"})
	if recBadPurpose.Code != http.StatusUnprocessableEntity || recBadPurpose.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(recBadPurpose.Body.String(), `"articles.invalid_purpose"`) {
		t.Fatalf("expected localized 422 invalid_purpose, got %d %s %s", recBadPurpose.Code, recBadPurpose.Header().Get("Content-Language"), recBadPurpose.Body.String())
	}

	// 2. Reject invalid embed on create (422 articles.invalid_embed).
	recBadEmbed := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":    "Bad Embed Article",
		"format":   "markdown",
		"markdown": "Check ::embed[video:missing-999]",
	}, nil)
	if recBadEmbed.Code != http.StatusUnprocessableEntity || !strings.Contains(recBadEmbed.Body.String(), `"articles.invalid_embed"`) {
		t.Fatalf("expected 422 articles.invalid_embed, got %d %s", recBadEmbed.Code, recBadEmbed.Body.String())
	}

	// 3. Create published Markdown article with XSS payload + valid embed + GeoIP.
	recCreate := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":   "Distributed Systems Notes",
		"summary": "A concise guide",
		"format":  "markdown",
		"markdown": strings.Join([]string{
			"# Overview",
			"This paragraph has teh classic typo.",
			`<script>alert("xss")</script>`,
			`<img src="https://cdn.example.test/x.png" onerror="alert(1)">`,
			`::embed[video:vid-42]`,
		}, "\n\n"),
		"tags": []string{"distributed", "go"},
	}, nil)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create article failed: %d %s", recCreate.Code, recCreate.Body.String())
	}
	if !strings.Contains(recCreate.Body.String(), `"commentPolicy":{"mode":"open"}`) || !strings.Contains(recCreate.Body.String(), `"ipRegion":{"countryCode":"JP","regionName":"Tokyo"}`) {
		t.Fatalf("expected camelCase commentPolicy and ipRegion in create response: %s", recCreate.Body.String())
	}
	var createdResp struct {
		Data ArticleDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(recCreate.Body.Bytes(), &createdResp); err != nil {
		t.Fatal(err)
	}
	art := createdResp.Data
	if strings.Contains(strings.ToLower(art.SanitizedHTML), "<script") || strings.Contains(strings.ToLower(art.SanitizedHTML), "onerror=") {
		t.Fatalf("XSS leaked into sanitizedHtml: %s", art.SanitizedHTML)
	}
	if len(art.TOC) != 1 || len(art.Paragraphs) == 0 || art.IPRegion == nil || art.IPRegion.RegionName != "Tokyo" {
		t.Fatalf("unexpected article metadata: toc=%+v paras=%+v ip=%+v", art.TOC, art.Paragraphs, art.IPRegion)
	}

	// 4. Reader fetches GET /api/v1/articles/{articleId} -> receives X-Robots-Tag + hydrated embeddedCards!
	guard.setViewer(reader)
	recGet := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+art.ArticleID, map[string]string{"articleId": art.ArticleID}, nil, nil)
	if recGet.Code != http.StatusOK {
		t.Fatalf("get article failed: %d %s", recGet.Code, recGet.Body.String())
	}
	if got := recGet.Header().Get("X-Robots-Tag"); got != "noindex, nofollow, noai, noimageai" {
		t.Fatalf("unexpected X-Robots-Tag: %q", got)
	}
	var getResp struct {
		Data ArticleDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(recGet.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if len(getResp.Data.EmbeddedCards) != 1 || !getResp.Data.EmbeddedCards[0].Available || getResp.Data.EmbeddedCards[0].Title != "Demo Video" {
		t.Fatalf("expected hydrated embeddedCards, got %+v", getResp.Data.EmbeddedCards)
	}

	// 5. Reader submits errata targeting exact paragraph hash; invalid hash is rejected with 422.
	recBadHash := doJSON("POST /api/v1/articles/{articleId}/errata", http.MethodPost, "/api/v1/articles/"+art.ArticleID+"/errata", map[string]string{"articleId": art.ArticleID}, map[string]any{
		"paragraphHash":    "0000000000000000",
		"originalExcerpt":  "teh",
		"suggestedExcerpt": "the",
		"reason":           "typo",
	}, nil)
	if recBadHash.Code != http.StatusUnprocessableEntity || !strings.Contains(recBadHash.Body.String(), `"articles.invalid_paragraph_hash"`) {
		t.Fatalf("expected 422 invalid_paragraph_hash, got %d %s", recBadHash.Code, recBadHash.Body.String())
	}

	recErrata := doJSON("POST /api/v1/articles/{articleId}/errata", http.MethodPost, "/api/v1/articles/"+art.ArticleID+"/errata", map[string]string{"articleId": art.ArticleID}, map[string]any{
		"paragraphHash":    art.Paragraphs[0].Hash,
		"originalExcerpt":  "teh",
		"suggestedExcerpt": "the",
		"reason":           "Fix spelling error",
	}, nil)
	if recErrata.Code != http.StatusCreated {
		t.Fatalf("create errata failed: %d %s", recErrata.Code, recErrata.Body.String())
	}
	var errataResp struct {
		Data ErrataDTO `json:"data"`
	}
	if err := json.Unmarshal(recErrata.Body.Bytes(), &errataResp); err != nil {
		t.Fatal(err)
	}

	// Author accepts errata -> creates revision #2 linked to errataId!
	guard.setViewer(author)
	recAccept := doJSON("POST /api/v1/articles/{articleId}/errata/{errataId}/accept", http.MethodPost, "/api/v1/articles/"+art.ArticleID+"/errata/"+errataResp.Data.ErrataID+"/accept", map[string]string{
		"articleId": art.ArticleID,
		"errataId":  errataResp.Data.ErrataID,
	}, map[string]any{"reviewNote": "Fixed!", "changeSummary": "Fix typo from errata"}, nil)
	if recAccept.Code != http.StatusOK {
		t.Fatalf("accept errata failed: %d %s", recAccept.Code, recAccept.Body.String())
	}
	var acceptResp struct {
		Data AcceptErrataResponseDTO `json:"data"`
	}
	if err := json.Unmarshal(recAccept.Body.Bytes(), &acceptResp); err != nil {
		t.Fatal(err)
	}
	if acceptResp.Data.Article.CurrentRevision != 2 || acceptResp.Data.Revision == nil || acceptResp.Data.Revision.ErrataID != errataResp.Data.ErrataID {
		t.Fatalf("unexpected accept response: %+v", acceptResp.Data)
	}

	// 6. Diff revisions 1 -> 2 via sergi/go-diff!
	guard.setViewer(reader)
	recDiff := doJSON("GET /api/v1/articles/{articleId}/revisions/{fromRev}/diff/{toRev}", http.MethodGet, "/api/v1/articles/"+art.ArticleID+"/revisions/1/diff/2", map[string]string{
		"articleId": art.ArticleID,
		"fromRev":   "1",
		"toRev":     "2",
	}, nil, nil)
	if recDiff.Code != http.StatusOK {
		t.Fatalf("diff failed: %d %s", recDiff.Code, recDiff.Body.String())
	}
	var diffResp struct {
		Data RevisionDiffDTO `json:"data"`
	}
	if err := json.Unmarshal(recDiff.Body.Bytes(), &diffResp); err != nil {
		t.Fatal(err)
	}
	if diffResp.Data.Summary.ChangeCount == 0 || len(diffResp.Data.Segments) == 0 {
		t.Fatalf("expected non-empty diff segments: %+v", diffResp.Data)
	}
	if !strings.Contains(recDiff.Body.String(), `"changeCount":`) || !strings.Contains(recDiff.Body.String(), `"addedChars":`) || !strings.Contains(recDiff.Body.String(), `"op":"`) {
		t.Fatalf("expected camelCase diff JSON keys, got: %s", recDiff.Body.String())
	}

	// 7. Anthology CRUD + article ordering + subscription atomic count!
	guard.setViewer(author)
	recAnth := doJSON("POST /api/v1/anthologies", http.MethodPost, "/api/v1/anthologies", nil, map[string]any{
		"title":       "Distributed Systems Column",
		"description": "Weekly essays",
	}, nil)
	if recAnth.Code != http.StatusCreated {
		t.Fatalf("create anthology failed: %d %s", recAnth.Code, recAnth.Body.String())
	}
	var anthResp struct {
		Data AnthologyDTO `json:"data"`
	}
	if err := json.Unmarshal(recAnth.Body.Bytes(), &anthResp); err != nil {
		t.Fatal(err)
	}
	anthID := anthResp.Data.AnthologyID

	recOrder := doJSON("PUT /api/v1/anthologies/{anthologyId}/articles", http.MethodPut, "/api/v1/anthologies/"+anthID+"/articles", map[string]string{"anthologyId": anthID}, map[string]any{
		"items": []map[string]any{
			{"articleId": art.ArticleID, "order": 1, "chapterTitle": "Ch 1: Overview"},
		},
	}, nil)
	if recOrder.Code != http.StatusOK {
		t.Fatalf("set anthology articles failed: %d %s", recOrder.Code, recOrder.Body.String())
	}

	guard.setViewer(reader)
	recSub := doJSON("PUT /api/v1/anthologies/{anthologyId}/subscription", http.MethodPut, "/api/v1/anthologies/"+anthID+"/subscription", map[string]string{"anthologyId": anthID}, nil, nil)
	if recSub.Code != http.StatusOK || !strings.Contains(recSub.Body.String(), `"subscriberCount":1`) {
		t.Fatalf("subscribe anthology failed: %d %s", recSub.Code, recSub.Body.String())
	}

	// 8. Admin moderation flow & audit events!
	guard.setViewer(author)
	recPendingCreate := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":  "Pending AST Article",
		"format": "ast",
		"status": "pending",
		"astBlocks": []ASTBlockDTO{
			{Type: "heading", Level: 1, Text: "Review Me"},
			{Type: "paragraph", Text: "Structured AST body."},
		},
	}, nil)
	if recPendingCreate.Code != http.StatusCreated {
		t.Fatalf("create pending AST article failed: %d %s", recPendingCreate.Code, recPendingCreate.Body.String())
	}
	var pendingResp struct {
		Data ArticleDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(recPendingCreate.Body.Bytes(), &pendingResp); err != nil {
		t.Fatal(err)
	}
	pendingID := pendingResp.Data.ArticleID

	const detailRoute = "GET /api/v1/admin/articles/pending/{articleId}"
	if route, ok := routes[detailRoute]; !ok || route.Permission != "admin.articles.moderate" {
		t.Fatalf("pending detail missing moderation guard: %v", ok)
	}
	pendingDetail := func() *httptest.ResponseRecorder {
		return doJSON(detailRoute, http.MethodGet, "/api/v1/admin/articles/pending/"+pendingID, map[string]string{"articleId": pendingID}, nil, nil)
	}
	guard.setViewer(nil)
	if res := pendingDetail(); res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous pending detail: %d", res.Code)
	}
	guard.setViewer(reader)
	guard.permOK = false
	if res := pendingDetail(); res.Code != http.StatusForbidden {
		t.Fatalf("unprivileged pending detail: %d", res.Code)
	}
	guard.permOK = true
	guard.setViewer(admin)
	if res := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+pendingID, map[string]string{"articleId": pendingID}, nil, nil); res.Code != http.StatusNotFound {
		t.Fatalf("public read exposed a pending article: %d", res.Code)
	}
	res := pendingDetail()
	var preview struct {
		Data ArticleDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if res.Code != http.StatusOK || res.Header().Get("Cache-Control") != "no-store" || preview.Data.ArticleID != pendingID || !strings.Contains(preview.Data.SanitizedHTML, "Structured AST body.") {
		t.Fatalf("missing private pending preview: %d %s", res.Code, res.Body.String())
	}

	guard.setViewer(admin)
	recApprove := doJSON("POST /api/v1/admin/articles/{articleId}/approve", http.MethodPost, "/api/v1/admin/articles/"+pendingID+"/approve", map[string]string{"articleId": pendingID}, map[string]any{"youthPoolApproved": true}, nil)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("admin approve failed: %d %s", recApprove.Code, recApprove.Body.String())
	}
	if res := pendingDetail(); res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), "articles.not_found") {
		t.Fatalf("published article returned by pending preview: %d %s", res.Code, res.Body.String())
	}
	recAdminDel := doJSON("DELETE /api/v1/admin/articles/{articleId}", http.MethodDelete, "/api/v1/admin/articles/"+pendingID, map[string]string{"articleId": pendingID}, nil, nil)
	if recAdminDel.Code != http.StatusNoContent {
		t.Fatalf("admin delete failed: %d %s", recAdminDel.Code, recAdminDel.Body.String())
	}
	if len(auditSpy.events) != 2 || auditSpy.events[0].Action.String() != "articles.admin.approve" || auditSpy.events[1].Action.String() != "articles.admin.delete" {
		t.Fatalf("unexpected admin audit events: %+v", auditSpy.events)
	}
}

type fakeTagResolver struct {
	canon  map[int64]int64
	expand map[int64][]int64
}

func (f fakeTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c, ok := f.canon[id]; ok {
			out = append(out, c)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if ex, ok := f.expand[id]; ok {
			out = append(out, ex...)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func (f fakeTagResolver) BatchCardsLocalized(_ context.Context, _ []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	return map[int64]ResolvedTagCard{}, nil
}

type fakeContentPolicy struct {
	rules map[string]BlockRuleSet
}

func (f fakeContentPolicy) ForAccount(_ context.Context, accountID string) (BlockRuleSet, error) {
	return f.rules[accountID], nil
}

func (f fakeContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

type fakeBlocking struct {
	pairs map[string]bool
}

func (f fakeBlocking) BlockRelations(_ context.Context, viewer, target string, _ int64) (bool, bool, bool, error) {
	return f.pairs[viewer+"->"+target], f.pairs[target+"->"+viewer], false, nil
}

type fakeEntitlements struct {
	allow  map[string]bool
	lastIn entitlement.WorkAccessRequest
}

func (f *fakeEntitlements) CheckWorkAccess(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	f.lastIn = req
	if f.allow[req.ViewerAccountID+":"+req.WorkID] {
		return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok", MatchedSource: "sponsorship"}, nil
	}
	return entitlement.WorkAccessDecision{Allowed: false, Reason: "sponsor_required"}, nil
}

func (*fakeEntitlements) GetPlaybackPolicy(_ context.Context, _, _, _ string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

type fakeDisclosures struct {
	byKey map[string]WorkDisclosure
}

func (f fakeDisclosures) BatchWorkDisclosures(_ context.Context, keys []string) (map[string]WorkDisclosure, error) {
	out := make(map[string]WorkDisclosure, len(keys))
	for _, k := range keys {
		if d, ok := f.byKey[k]; ok {
			out[k] = d
		}
	}
	return out, nil
}

func TestArticlesPhase4CrossDomainHooks(t *testing.T) {
	ds := datastoretest.NewStore(t, "domains.articles", store.Schema())
	st := &store.ArticleStore{Store: ds}

	guard := &fakeGuard{permOK: true}
	blockedAuthor := "author-blocked"
	ent := &fakeEntitlements{allow: map[string]bool{}}
	disc := fakeDisclosures{byKey: map[string]WorkDisclosure{}}
	h := Handlers{
		Store:         st,
		Richtext:      richtext.New(),
		Guard:         guard,
		Responder:     stubResponder{},
		Blocking:      fakeBlocking{pairs: map[string]bool{"blocked-viewer->author-1": true}},
		ContentPolicy: fakeContentPolicy{rules: map[string]BlockRuleSet{
			"reader-2": {
				Viewer:  "reader-2",
				Authors: []*string{&blockedAuthor},
				Tags:    []float64{500},
			},
		}},
		Entitlements: ent,
		Tags: fakeTagResolver{
			canon:  map[int64]int64{99: 100},
			expand: map[int64][]int64{500: {500, 501}},
		},
		Disclosures: disc,
		Clock:       fixedClock{t: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)},
	}

	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	doJSON := func(routeID, method, target string, pathVals map[string]string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, target, &buf)
		for k, v := range pathVals {
			req.SetPathValue(k, v)
		}
		rec := httptest.NewRecorder()
		routes[routeID].Handle.ServeHTTP(rec, req)
		return rec
	}

	author1 := &access.Principal{AccountID: "author-1", UID: 1001}
	authorBlocked := &access.Principal{AccountID: blockedAuthor, UID: 1002}
	reader2 := &access.Principal{AccountID: "reader-2", UID: 2002}
	blockedViewer := &access.Principal{AccountID: "blocked-viewer", UID: 2003}

	// 1. Canonicalize tagIds on write while preserving free-text tags, and verify commercial disclosure overlay.
	guard.setViewer(author1)
	recClean := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":                       "Clean Canon Essay",
		"format":                      "markdown",
		"markdown":                    "Body text.",
		"tags":                        []string{"legacy-tag"},
		"tagIds":                      []int64{99, 100, 200},
		"containsCommercialPromotion": true,
		"disclosureLabel":             "Creator Promo",
	})
	if recClean.Code != http.StatusCreated {
		t.Fatalf("create clean article: %d %s", recClean.Code, recClean.Body.String())
	}
	var cleanResp struct{ Data ArticleDetailDTO `json:"data"` }
	if err := json.Unmarshal(recClean.Body.Bytes(), &cleanResp); err != nil {
		t.Fatal(err)
	}
	if len(cleanResp.Data.Tags) != 1 || cleanResp.Data.Tags[0] != "legacy-tag" {
		t.Fatalf("expected backward-compatible tags preserved, got %+v", cleanResp.Data.Tags)
	}
	if len(cleanResp.Data.TagIDs) != 2 || cleanResp.Data.TagIDs[0] != 100 || cleanResp.Data.TagIDs[1] != 200 {
		t.Fatalf("expected canonicalized deduplicated tagIds [100 200], got %+v", cleanResp.Data.TagIDs)
	}
	if cleanResp.Data.CommercialDisclosure == nil || !cleanResp.Data.CommercialDisclosure.ContainsCommercialPromotion || cleanResp.Data.CommercialDisclosure.Locked || cleanResp.Data.CommercialDisclosure.DisclosureLabel != "Creator Promo" {
		t.Fatalf("unexpected self-declared disclosure: %+v", cleanResp.Data.CommercialDisclosure)
	}

	// Overlay locked brand deal disclosure for clean article.
	disc.byKey["article:"+cleanResp.Data.ArticleID] = WorkDisclosure{
		ContainsCommercialPromotion: true,
		DisclosureLabel:             "Sponsored by Acme",
		BrandDealID:                 "deal-99",
		BrandName:                   "Acme Corp",
		Locked:                      true,
	}
	recGetLocked := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+cleanResp.Data.ArticleID, map[string]string{"articleId": cleanResp.Data.ArticleID}, nil)
	if recGetLocked.Code != http.StatusOK {
		t.Fatalf("get locked disclosure article: %d %s", recGetLocked.Code, recGetLocked.Body.String())
	}
	var lockedResp struct{ Data ArticleDetailDTO `json:"data"` }
	if err := json.Unmarshal(recGetLocked.Body.Bytes(), &lockedResp); err != nil {
		t.Fatal(err)
	}
	if lockedResp.Data.CommercialDisclosure == nil || !lockedResp.Data.CommercialDisclosure.Locked || lockedResp.Data.CommercialDisclosure.BrandDealID != "deal-99" || lockedResp.Data.DisclosureLabel != "Sponsored by Acme" {
		t.Fatalf("expected locked brand deal disclosure overlay, got %+v", lockedResp.Data.CommercialDisclosure)
	}

	// 2. Blocking content-policy filters blocked tag (including synonym 501) and blocked author in public listing.
	recBlockedTag := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":    "Spoiler Essay",
		"format":   "markdown",
		"markdown": "Spoiler body.",
		"tagIds":   []int64{501},
	})
	if recBlockedTag.Code != http.StatusCreated {
		t.Fatalf("create blocked-tag article: %d %s", recBlockedTag.Code, recBlockedTag.Body.String())
	}
	guard.setViewer(authorBlocked)
	recBlockedAuthor := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":    "Blocked Author Essay",
		"format":   "markdown",
		"markdown": "Hidden body.",
		"tagIds":   []int64{200},
	})
	if recBlockedAuthor.Code != http.StatusCreated {
		t.Fatalf("create blocked-author article: %d %s", recBlockedAuthor.Code, recBlockedAuthor.Body.String())
	}

	guard.setViewer(reader2)
	recList := doJSON("GET /api/v1/articles", http.MethodGet, "/api/v1/articles", nil, nil)
	if recList.Code != http.StatusOK {
		t.Fatalf("list articles: %d %s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Data []ArticleSummaryDTO `json:"data"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Data) != 1 || listResp.Data[0].ArticleID != cleanResp.Data.ArticleID {
		t.Fatalf("expected only clean article after author+tag blocking, got %+v", listResp.Data)
	}
	if listResp.Data[0].CommercialDisclosure == nil || !listResp.Data[0].CommercialDisclosure.Locked {
		t.Fatalf("expected locked disclosure overlay in list response, got %+v", listResp.Data[0].CommercialDisclosure)
	}

	// 3. Entitlement gating (sponsors_only / paid / vip_only), fail-closed, allow, owner bypass, and trial preview pass-through.
	guard.setViewer(author1)
	recGated := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":          "Sponsor Deep Dive",
		"format":         "markdown",
		"markdown":       "Exclusive body.",
		"visibility":     "sponsors_only",
		"requiredTierId": "tier-gold",
	})
	if recGated.Code != http.StatusCreated {
		t.Fatalf("create gated article: %d %s", recGated.Code, recGated.Body.String())
	}
	var gatedResp struct{ Data ArticleDetailDTO `json:"data"` }
	if err := json.Unmarshal(recGated.Body.Bytes(), &gatedResp); err != nil {
		t.Fatal(err)
	}
	gatedID := gatedResp.Data.ArticleID

	// Guest denied (fail-closed).
	guard.setViewer(nil)
	recGuestDeny := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+gatedID, map[string]string{"articleId": gatedID}, nil)
	if recGuestDeny.Code != http.StatusForbidden || !strings.Contains(recGuestDeny.Body.String(), `"articles.entitlement_required"`) {
		t.Fatalf("expected 403 articles.entitlement_required for guest, got %d %s", recGuestDeny.Code, recGuestDeny.Body.String())
	}

	// Unentitled signed-in reader denied.
	guard.setViewer(reader2)
	recReaderDeny := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+gatedID, map[string]string{"articleId": gatedID}, nil)
	if recReaderDeny.Code != http.StatusForbidden || !strings.Contains(recReaderDeny.Body.String(), `"articles.entitlement_required"`) {
		t.Fatalf("expected 403 articles.entitlement_required for unentitled reader, got %d %s", recReaderDeny.Code, recReaderDeny.Body.String())
	}
	if ent.lastIn.WorkKind != "article" || ent.lastIn.RequiredGate != "sponsors_only" || ent.lastIn.RequiredTierID != "tier-gold" {
		t.Fatalf("unexpected WorkAccessRequest: %+v", ent.lastIn)
	}

	// Entitled reader allowed.
	ent.allow["reader-2:"+gatedID] = true
	recReaderAllow := doJSON("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+gatedID, map[string]string{"articleId": gatedID}, nil)
	if recReaderAllow.Code != http.StatusOK {
		t.Fatalf("expected 200 for entitled reader, got %d %s", recReaderAllow.Code, recReaderAllow.Body.String())
	}

	// Trial preview chapter passes through even when guest / evaluator nil, except blocked viewers are still denied.
	guard.setViewer(author1)
	recTrial := doJSON("POST /api/v1/articles", http.MethodPost, "/api/v1/articles", nil, map[string]any{
		"title":          "Paid Trial Chapter",
		"format":         "markdown",
		"markdown":       "Free sample chapter.",
		"visibility":     "paid",
		"isTrialPreview": true,
	})
	if recTrial.Code != http.StatusCreated {
		t.Fatalf("create trial article: %d %s", recTrial.Code, recTrial.Body.String())
	}
	var trialResp struct{ Data ArticleDetailDTO `json:"data"` }
	if err := json.Unmarshal(recTrial.Body.Bytes(), &trialResp); err != nil {
		t.Fatal(err)
	}
	trialID := trialResp.Data.ArticleID

	// Fail-closed nil evaluator test: non-trial gated denies, trial preview passes through, author bypasses.
	hNil := h
	hNil.Entitlements = nil
	routesNil := fakeRoutes{}
	if err := hNil.Register(routesNil); err != nil {
		t.Fatal(err)
	}
	doNil := func(routeID, method, target string, pathVals map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, nil)
		for k, v := range pathVals {
			req.SetPathValue(k, v)
		}
		rec := httptest.NewRecorder()
		routesNil[routeID].Handle.ServeHTTP(rec, req)
		return rec
	}

	guard.setViewer(reader2)
	recNilDeny := doNil("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+gatedID, map[string]string{"articleId": gatedID})
	if recNilDeny.Code != http.StatusForbidden || !strings.Contains(recNilDeny.Body.String(), `"articles.entitlement_required"`) {
		t.Fatalf("expected fail-closed 403 when evaluator nil, got %d %s", recNilDeny.Code, recNilDeny.Body.String())
	}
	guard.setViewer(author1)
	recAuthorBypass := doNil("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+gatedID, map[string]string{"articleId": gatedID})
	if recAuthorBypass.Code != http.StatusOK {
		t.Fatalf("expected author bypass when evaluator nil, got %d %s", recAuthorBypass.Code, recAuthorBypass.Body.String())
	}
	guard.setViewer(nil)
	recTrialGuest := doNil("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+trialID, map[string]string{"articleId": trialID})
	if recTrialGuest.Code != http.StatusOK {
		t.Fatalf("expected trial preview pass-through for guest, got %d %s", recTrialGuest.Code, recTrialGuest.Body.String())
	}
	guard.setViewer(blockedViewer)
	recTrialBlocked := doNil("GET /api/v1/articles/{articleId}", http.MethodGet, "/api/v1/articles/"+trialID, map[string]string{"articleId": trialID})
	if recTrialBlocked.Code != http.StatusForbidden || !strings.Contains(recTrialBlocked.Body.String(), `"articles.user_blocked"`) {
		t.Fatalf("expected blocked viewer denied even on trial preview, got %d %s", recTrialBlocked.Code, recTrialBlocked.Body.String())
	}
}
