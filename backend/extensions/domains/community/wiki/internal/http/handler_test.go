package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/richtext"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/store"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu     sync.RWMutex
	viewer *access.Principal
	permOK bool
}

func (g *fakeGuard) setViewer(p *access.Principal, permOK bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
	g.permOK = permOK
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

type fakePerms struct {
	mu      sync.RWMutex
	allowed map[string]bool
}

func (p *fakePerms) AllowedPermission(_ context.Context, principal access.Principal, code string) (bool, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.allowed[principal.AccountID+":"+code], nil
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	// Test recorder write does not require retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// Test recorder write does not require retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	// Test recorder write does not require retry handling.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:    spec.Code,
			Message: spec.Message,
			Details: spec.Details,
		},
	})
}

func (stubResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type stubTagResolver struct{}

func (stubTagResolver) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, len(ids))
	for i, id := range ids {
		if id == 999 {
			out[i] = 100
		} else {
			out[i] = id
		}
	}
	return out, nil
}

func (stubTagResolver) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	out := append([]int64{}, ids...)
	for _, id := range ids {
		if id == 100 {
			out = append(out, 101)
		}
	}
	return out, nil
}

func (stubTagResolver) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	out := make(map[int64]ResolvedTagCard, len(ids))
	for _, id := range ids {
		out[id] = ResolvedTagCard{
			TagID:          id,
			CanonicalTagID: id,
			DefaultLocale:  "en",
			DisplayName:    "TagName",
		}
	}
	return out, nil
}

type stubUploadSigner struct{}

func (stubUploadSigner) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	return DirectUploadGrant{
		AssetKey:  "uploads/" + purpose + "/" + owner + "/img1.webp",
		UploadURL: "https://storage.example/upload/img1.webp",
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": "image/webp"},
		ExpiresAt: time.Now().Add(10 * time.Minute).UnixMilli(),
	}, nil
}

type stubContentFilter struct{}

func (stubContentFilter) Check(_ context.Context, text string) contentfilter.Decision {
	if strings.Contains(strings.ToLower(text), "forbidden-spam") {
		return contentfilter.Decision{Action: contentfilter.ActionReject, MatchedWords: []string{"forbidden-spam"}}
	}
	return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
}

type spyAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (s *spyAudit) Record(_ context.Context, ev audit.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

type memCacheNS struct {
	mu    sync.Mutex
	items map[string]hotcache.Entry
}

func (m *memCacheNS) GetOrLoad(ctx context.Context, k string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	if v, ok := m.Get(ctx, k); ok {
		return v, nil
	}
	e, err := load(ctx)
	if err != nil {
		return nil, err
	}
	m.Set(ctx, k, e)
	return e.Value, nil
}
func (m *memCacheNS) Get(_ context.Context, k string) (any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.items[k]
	return e.Value, ok
}
func (m *memCacheNS) Set(_ context.Context, k string, e hotcache.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[k] = e
}
func (m *memCacheNS) Delete(k string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, k)
}
func (m *memCacheNS) Purge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items = map[string]hotcache.Entry{}
}

type memCacheFactory struct{ ns *memCacheNS }

func (f memCacheFactory) Namespace(hotcache.Spec) (hotcache.Namespace, error) { return f.ns, nil }

type mutableRuntimeCfg struct {
	mu  sync.RWMutex
	raw []byte
}

func (m *mutableRuntimeCfg) Set(raw string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.raw = []byte(raw)
}

func (m *mutableRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if ns != "wiki" || len(m.raw) == 0 {
		return nil, 0, false, nil
	}
	return m.raw, 1, true, nil
}

func setupHTTPTest(t *testing.T) (*http.ServeMux, *fakeGuard, *fakePerms, *spyAudit, *mutableRuntimeCfg) {
	t.Helper()
	ds := datastoretest.NewStore(t, "domains.wiki", store.Schema())
	rcfg := &mutableRuntimeCfg{}
	cacheFac := memCacheFactory{ns: &memCacheNS{items: map[string]hotcache.Entry{}}}
	st := &store.WikiStore{
		Store:      ds,
		RuntimeCfg: rcfg,
	}
	if err := st.InitCache(cacheFac); err != nil {
		t.Fatalf("InitCache: %v", err)
	}

	guard := &fakeGuard{}
	perms := &fakePerms{allowed: map[string]bool{}}
	aud := &spyAudit{}
	routes := fakeRoutes{}
	if err := (Handlers{
		Store:         st,
		Richtext:      richtext.New(),
		Guard:         guard,
		Responder:     stubResponder{},
		RuntimeCfg:    rcfg,
		Tags:          stubTagResolver{},
		Permissions:   perms,
		PurposeUpload: stubUploadSigner{},
		ContentFilter: stubContentFilter{},
		Audit:         aud,
	}).Register(routes); err != nil {
		t.Fatalf("Register: %v", err)
	}

	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	}
	return mux, guard, perms, aud, rcfg
}

func doJSON(t *testing.T, mux *http.ServeMux, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func decodeErrorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env transport.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope (%s): %v", rec.Body.String(), err)
	}
	return env.Error.Code
}

func TestWikiEndToEndHTTPWorkflow(t *testing.T) {
	mux, guard, perms, aud, rcfg := setupHTTPTest(t)
	userA := &access.Principal{AccountID: "acct-a", UID: 1001}
	userB := &access.Principal{AccountID: "acct-b", UID: 1002}
	mod := &access.Principal{AccountID: "acct-mod", UID: 9001}
	perms.allowed["acct-mod:"+AdminModeratePermission] = true

	// 1. Upload session (wiki-image).
	guard.setViewer(userA, false)
	rec := doJSON(t, mux, http.MethodPost, "/api/v1/wiki/image-upload-sessions", map[string]any{
		"contentType": "image/webp",
		"maxBytes":    1024 * 1024,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload session status = %d body = %s", rec.Code, rec.Body.String())
	}
	var upEnv struct {
		Data ImageUploadGrantDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &upEnv); err != nil {
		t.Fatal(err)
	}
	if upEnv.Data.Purpose != "wiki-image" || upEnv.Data.AssetKey == "" {
		t.Fatalf("unexpected upload grant: %+v", upEnv.Data)
	}

	// 2. Create wiki entry (canonicalizes tag 999 -> 100, strips XSS, builds TOC).
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries", map[string]any{
		"slug":         "sakuga-guide",
		"title":        "Sakuga Guide",
		"aliases":      []string{"Sakuga", "作画"},
		"summary":      "High-effort key animation sequences.",
		"bodyMarkdown": "## Origins\n\n<script>evil()</script>Initial sakuga text.",
		"coverKey":     upEnv.Data.AssetKey,
		"tagIds":       []int64{999, 200},
		"category":     "animation",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create entry status = %d body = %s", rec.Code, rec.Body.String())
	}
	var entryEnv struct {
		Data EntryDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &entryEnv); err != nil {
		t.Fatal(err)
	}
	entry := entryEnv.Data
	if entry.EntryID == "" || entry.Slug != "sakuga-guide" || entry.CurrentRevision != 1 {
		t.Fatalf("unexpected created entry: %+v", entry)
	}
	if strings.Contains(entry.BodyHTML, "<script>") || len(entry.TOC) != 1 || entry.TagIDs[0] != 100 {
		t.Fatalf("sanitization/TOC/tag canonicalization failed: %+v", entry)
	}

	// 3. Get entry by BOTH entryId and slug; list entries with tag expansion & filters.
	guard.setViewer(nil, false)
	for _, ref := range []string{entry.EntryID, "sakuga-guide"} {
		rec = doJSON(t, mux, http.MethodGet, "/api/v1/wiki/entries/"+ref, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET entry %s status = %d body = %s", ref, rec.Code, rec.Body.String())
		}
	}
	rec = doJSON(t, mux, http.MethodGet, "/api/v1/wiki/entries?q=作画&category=animation&tagIds=100&locked=false", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET entries status = %d body = %s", rec.Code, rec.Body.String())
	}
	var listEnv struct {
		Data []EntrySummaryDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil || len(listEnv.Data) != 1 {
		t.Fatalf("unexpected list entries response: %s err=%v", rec.Body.String(), err)
	}

	// 4. Collaborator userB creates two proposals targeting rev #1, plus one to withdraw.
	guard.setViewer(userB, false)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries/sakuga-guide/proposals", map[string]any{
		"baseRevision":         1,
		"proposedTitle":        "Sakuga Complete Guide",
		"proposedAliases":      []string{"sakuga", "作画", "genga"},
		"proposedBodyMarkdown": "## Origins\n\nInitial sakuga text.\n\n## Key Animators\n\nNotable creators.",
		"changeSummary":        "add key animators section",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create proposal 1 status = %d body = %s", rec.Code, rec.Body.String())
	}
	var prop1Env struct {
		Data ProposalDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &prop1Env); err != nil {
		t.Fatal(err)
	}
	prop1 := prop1Env.Data
	if !prop1.DiffFromBase.TitleChanged || !prop1.DiffFromBase.AliasesChanged || prop1.DiffFromBase.Summary.AddedChars == 0 {
		t.Fatalf("expected semantic diff on proposal 1: %+v", prop1.DiffFromBase)
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries/"+entry.EntryID+"/proposals", map[string]any{
		"baseRevision":         1,
		"proposedBodyMarkdown": "## Origins\n\nCompeting revision content.",
		"changeSummary":        "competing edit",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create proposal 2 status = %d body = %s", rec.Code, rec.Body.String())
	}
	var prop2Env struct {
		Data ProposalDetailDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &prop2Env); err != nil {
		t.Fatal(err)
	}
	prop2 := prop2Env.Data

	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries/sakuga-guide/proposals", map[string]any{
		"proposedSummary": "Temporary typo fix",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create proposal 3 status = %d", rec.Code)
	}
	var prop3Env struct {
		Data ProposalDetailDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prop3Env)
	prop3ID := prop3Env.Data.ProposalID

	// Non-proposer userA cannot withdraw userB's proposal -> 403 wiki.forbidden.
	guard.setViewer(userA, false)
	rec = doJSON(t, mux, http.MethodDelete, "/api/v1/wiki/proposals/"+prop3ID, nil)
	if rec.Code != http.StatusForbidden || decodeErrorCode(t, rec) != "wiki.forbidden" {
		t.Fatalf("expected 403 wiki.forbidden, got %d %s", rec.Code, rec.Body.String())
	}
	// Proposer userB withdraws prop3 -> 204 No Content.
	guard.setViewer(userB, false)
	rec = doJSON(t, mux, http.MethodDelete, "/api/v1/wiki/proposals/"+prop3ID, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("withdraw status = %d, want 204", rec.Code)
	}

	// 5. Public batch glossary lookup before approval.
	guard.setViewer(nil, false)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/glossary/batch", map[string]any{
		"keys": []string{"SAKUGA", "sakuga-guide", entry.EntryID},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("glossary batch status = %d body = %s", rec.Code, rec.Body.String())
	}
	var glEnv struct {
		Data BatchGlossaryResponseDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &glEnv); err != nil || len(glEnv.Data.Items) != 3 || glEnv.Data.Items["SAKUGA"].Title != "Sakuga Guide" {
		t.Fatalf("unexpected glossary response: %s", rec.Body.String())
	}

	// 6. Moderator approves proposal 1 -> rev #2, invalidates L1 cache, emits audit.
	guard.setViewer(mod, true)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/admin/wiki/proposals/"+prop1.ProposalID+"/approve", map[string]any{
		"reviewNote": "verified sources",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve prop1 status = %d body = %s", rec.Code, rec.Body.String())
	}
	var appEnv struct {
		Data ApproveProposalResponseDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &appEnv); err != nil {
		t.Fatal(err)
	}
	if appEnv.Data.Entry.CurrentRevision != 2 || appEnv.Data.Revision.RevisionNumber != 2 || appEnv.Data.Proposal.MergedRevision != 2 {
		t.Fatalf("unexpected approve response: %+v", appEnv.Data)
	}

	// Verify proposal 2 now shows isStale=true on GET /proposals/{id}.
	rec = doJSON(t, mux, http.MethodGet, "/api/v1/wiki/proposals/"+prop2.ProposalID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get prop2 status = %d", rec.Code)
	}
	var prop2Fresh struct {
		Data ProposalDetailDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &prop2Fresh)
	if !prop2Fresh.Data.IsStale || prop2Fresh.Data.CurrentRevision != 2 {
		t.Fatalf("expected prop2 to report isStale=true, got %+v", prop2Fresh.Data)
	}

	// Approving stale prop2 without forceMerge returns 409 wiki.revision_conflict!
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/admin/wiki/proposals/"+prop2.ProposalID+"/approve", map[string]any{})
	if rec.Code != http.StatusConflict || decodeErrorCode(t, rec) != "wiki.revision_conflict" {
		t.Fatalf("expected 409 wiki.revision_conflict, got %d %s", rec.Code, rec.Body.String())
	}

	// Moderator rejects prop2 -> 200 OK.
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/admin/wiki/proposals/"+prop2.ProposalID+"/reject", map[string]any{
		"reviewNote": "superseded by rev 2",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("reject prop2 status = %d body = %s", rec.Code, rec.Body.String())
	}

	// 7. Revisions list + semantic diff ?from=1&to=2 + append-only rollback to rev #1 (creates rev #3).
	rec = doJSON(t, mux, http.MethodGet, "/api/v1/wiki/entries/sakuga-guide/revisions/diff?from=1&to=2", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("diff revisions status = %d body = %s", rec.Code, rec.Body.String())
	}
	var diffEnv struct {
		Data RevisionDiffDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &diffEnv); err != nil || !diffEnv.Data.Diff.TitleChanged || diffEnv.Data.Diff.Summary.AddedChars == 0 {
		t.Fatalf("unexpected revision diff: %s", rec.Body.String())
	}

	rec = doJSON(t, mux, http.MethodPost, "/api/v1/admin/wiki/entries/sakuga-guide/rollback", map[string]any{
		"targetRevision": 1,
		"reason":         "restore baseline",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("rollback status = %d body = %s", rec.Code, rec.Body.String())
	}
	var rbEnv struct {
		Data RollbackResponseDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rbEnv); err != nil {
		t.Fatal(err)
	}
	if rbEnv.Data.Entry.CurrentRevision != 3 || rbEnv.Data.Revision.RollbackFromRevision != 1 || rbEnv.Data.Entry.Title != "Sakuga Guide" {
		t.Fatalf("unexpected rollback response: %+v", rbEnv.Data)
	}

	// 8. Lock entry: non-moderator gets 403 wiki.entry_locked; moderator succeeds; unlock re-enables non-moderator!
	rec = doJSON(t, mux, http.MethodPut, "/api/v1/admin/wiki/entries/sakuga-guide/lock", map[string]any{
		"reason": "vandalism protection",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("lock status = %d body = %s", rec.Code, rec.Body.String())
	}
	// Glossary cache invalidated -> reflects locked=true immediately!
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/glossary/batch", map[string]any{"keys": []string{"sakuga"}})
	var glLocked struct {
		Data BatchGlossaryResponseDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &glLocked)
	if !glLocked.Data.Items["sakuga"].Locked {
		t.Fatalf("expected glossary card locked=true after lock, got %+v", glLocked.Data)
	}

	guard.setViewer(userB, false)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries/sakuga-guide/proposals", map[string]any{
		"proposedSummary": "Blocked edit while locked",
	})
	if rec.Code != http.StatusForbidden || decodeErrorCode(t, rec) != "wiki.entry_locked" {
		t.Fatalf("expected 403 wiki.entry_locked, got %d %s", rec.Code, rec.Body.String())
	}

	// Moderator bypasses lock when proposing edit.
	guard.setViewer(mod, true)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/entries/sakuga-guide/proposals", map[string]any{
		"proposedSummary": "Moderator edit while locked",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("moderator proposal on locked entry status = %d body = %s", rec.Code, rec.Body.String())
	}

	// Unlock entry -> DELETE does not read body -> returns 200 with locked=false.
	rec = doJSON(t, mux, http.MethodDelete, "/api/v1/admin/wiki/entries/sakuga-guide/lock", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("unlock status = %d body = %s", rec.Code, rec.Body.String())
	}

	// 9. Dynamic runtimecfg: batch limit enforcement and feature disable toggle!
	rcfg.Set(`{"enabled": true, "glossaryBatchMaxSize": 2}`)
	rec = doJSON(t, mux, http.MethodPost, "/api/v1/wiki/glossary/batch", map[string]any{
		"keys": []string{"k1", "k2", "k3"},
	})
	if rec.Code != http.StatusUnprocessableEntity || decodeErrorCode(t, rec) != "wiki.batch_too_large" {
		t.Fatalf("expected 422 wiki.batch_too_large, got %d %s", rec.Code, rec.Body.String())
	}

	rcfg.Set(`{"enabled": false}`)
	rec = doJSON(t, mux, http.MethodGet, "/api/v1/wiki/entries", nil)
	if rec.Code != http.StatusServiceUnavailable || decodeErrorCode(t, rec) != "wiki.feature_disabled" {
		t.Fatalf("expected 503 wiki.feature_disabled, got %d %s", rec.Code, rec.Body.String())
	}

	// Audit events recorded across approve, reject, rollback, lock, unlock.
	if len(aud.events) < 5 {
		t.Fatalf("expected >=5 audit events, got %d", len(aud.events))
	}
}
