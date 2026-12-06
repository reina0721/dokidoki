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
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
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
	ctx, db := mongotest.MongoDatabase(t, 45*time.Second)
	adapter := mongoadapters.ForDatabase(db)
	conn := adapter.Connection()
	if err := store.Preparation().Ensure(ctx, conn); err != nil {
		t.Fatal(err)
	}
	st := &store.ArticleStore{DB: conn, Tx: adapter}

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
	if len(routes) != 28 {
		t.Fatalf("expected 28 registered routes, got %d", len(routes))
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

	guard.setViewer(admin)
	recApprove := doJSON("POST /api/v1/admin/articles/{articleId}/approve", http.MethodPost, "/api/v1/admin/articles/"+pendingID+"/approve", map[string]string{"articleId": pendingID}, map[string]any{"youthPoolApproved": true}, nil)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("admin approve failed: %d %s", recApprove.Code, recApprove.Body.String())
	}
	recAdminDel := doJSON("DELETE /api/v1/admin/articles/{articleId}", http.MethodDelete, "/api/v1/admin/articles/"+pendingID, map[string]string{"articleId": pendingID}, nil, nil)
	if recAdminDel.Code != http.StatusNoContent {
		t.Fatalf("admin delete failed: %d %s", recAdminDel.Code, recAdminDel.Body.String())
	}
	if len(auditSpy.events) != 2 || auditSpy.events[0].Action.String() != "articles.admin.approve" || auditSpy.events[1].Action.String() != "articles.admin.delete" {
		t.Fatalf("unexpected admin audit events: %+v", auditSpy.events)
	}
}
