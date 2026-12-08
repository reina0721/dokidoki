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
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeGuard struct {
	mu     sync.RWMutex
	viewer *access.Principal
	permOK bool
}

func (g *fakeGuard) setViewer(p *access.Principal) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.viewer = p
}

func (g *fakeGuard) setPermOK(ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.permOK = ok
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
	return access.ComplianceDecision{
		Allowed:   true,
		YouthOnly: principal != nil && principal.YouthMode,
	}, true
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	// Test response recorder writes never require retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}

func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// Test response recorder writes never require retry handling.
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	// Test response recorder writes never require retry handling.
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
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

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fakeRuntimeCfg struct {
	mu  sync.Mutex
	raw []byte
}

func (c *fakeRuntimeCfg) set(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.raw = []byte(raw)
}

func (c *fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ns != "topics" || len(c.raw) == 0 {
		return nil, 0, false, nil
	}
	return c.raw, 1, true, nil
}

type spyAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *spyAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

func (a *spyAudit) actions() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, len(a.events))
	for i, ev := range a.events {
		out[i] = ev.Action.String()
	}
	return out
}

type fakeAccounts struct {
	byID  map[string]AccountSummary
	byUID map[int64]AccountSummary
}

func (a fakeAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	v, ok := a.byID[id]
	return v, ok, nil
}
func (a fakeAccounts) ByUID(_ context.Context, uid int64) (AccountSummary, bool, error) {
	v, ok := a.byUID[uid]
	return v, ok, nil
}
func (a fakeAccounts) BatchByAccountIDs(_ context.Context, ids []string) (map[string]AccountSummary, error) {
	out := map[string]AccountSummary{}
	for _, id := range ids {
		if v, ok := a.byID[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (a fakeAccounts) BatchByUIDs(_ context.Context, uids []int64) (map[int64]AccountSummary, error) {
	out := map[int64]AccountSummary{}
	for _, uid := range uids {
		if v, ok := a.byUID[uid]; ok {
			out[uid] = v
		}
	}
	return out, nil
}

type fakeProfiles map[string]ProfileCard

func (p fakeProfiles) BatchByAccountIDs(_ context.Context, ids []string) (map[string]ProfileCard, error) {
	out := map[string]ProfileCard{}
	for _, id := range ids {
		if v, ok := p[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}
func (p fakeProfiles) BatchByUIDs(_ context.Context, uids []int64) (map[int64]ProfileCard, error) {
	out := map[int64]ProfileCard{}
	for _, card := range p {
		for _, uid := range uids {
			if card.UID == uid {
				out[uid] = card
			}
		}
	}
	return out, nil
}

type spyUploadSigner struct {
	lastPurpose string
}

func (u *spyUploadSigner) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	u.lastPurpose = purpose
	return DirectUploadGrant{
		AssetKey:  purpose + "-" + owner + "-01",
		UploadURL: "https://uploads.example.test/put",
		Method:    "PUT",
		Headers:   map[string]string{"Content-Type": "image/webp"},
	}, nil
}

type fakeWorks struct {
	items map[string]content.WorkSummary
}

func (w fakeWorks) ResolveWork(_ context.Context, _ string, kind, id string) (content.WorkSummary, bool, error) {
	v, ok := w.items[kind+":"+id]
	return v, ok, nil
}

type fakeContentPolicy struct {
	blockedAuthors  map[string][]string // viewer -> blocked author accountIDs
	blockedKeywords map[string][]string // viewer -> blocked keywords
}

func (c fakeContentPolicy) ForAccount(_ context.Context, viewer string) (BlockRuleSet, error) {
	var authors []*string
	for _, a := range c.blockedAuthors[viewer] {
		cp := a
		authors = append(authors, &cp)
	}
	return BlockRuleSet{
		Viewer:   viewer,
		Authors:  authors,
		Keywords: c.blockedKeywords[viewer],
	}, nil
}

func (c fakeContentPolicy) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	return nil, nil
}

type memCacheNamespace struct {
	mu    sync.Mutex
	items map[string]any
}

func (n *memCacheNamespace) GetOrLoad(ctx context.Context, key string, load func(context.Context) (hotcache.Entry, error)) (any, error) {
	n.mu.Lock()
	if v, ok := n.items[key]; ok {
		n.mu.Unlock()
		return v, nil
	}
	n.mu.Unlock()
	ent, err := load(ctx)
	if err != nil {
		return nil, err
	}
	if ent.TTL >= 0 {
		n.mu.Lock()
		n.items[key] = ent.Value
		n.mu.Unlock()
	}
	return ent.Value, nil
}

func (n *memCacheNamespace) Get(_ context.Context, key string) (any, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	v, ok := n.items[key]
	return v, ok
}
func (n *memCacheNamespace) Set(_ context.Context, key string, entry hotcache.Entry) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.items[key] = entry.Value
}
func (n *memCacheNamespace) Delete(key string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.items, key)
}
func (n *memCacheNamespace) Purge() {
	n.mu.Lock()
	defer n.mu.Unlock()
	clear(n.items)
}

type memCacheFactory struct {
	mu         sync.Mutex
	namespaces map[string]*memCacheNamespace
}

func (f *memCacheFactory) Namespace(spec hotcache.Spec) (hotcache.Namespace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.namespaces == nil {
		f.namespaces = map[string]*memCacheNamespace{}
	}
	ns := &memCacheNamespace{items: map[string]any{}}
	f.namespaces[spec.Name] = ns
	return ns, nil
}

type testEnv struct {
	store    *memTopicStore
	guard    *fakeGuard
	clock    *fakeClock
	cfg      *fakeRuntimeCfg
	audit    *spyAudit
	upload   *spyUploadSigner
	works    *fakeWorks
	policy   *fakeContentPolicy
	cache    *memCacheFactory
	routes   fakeRoutes
	mux      *http.ServeMux
	alice    access.Principal
	hostUser access.Principal
	admin    access.Principal
	blocked  access.Principal
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	cfg := &fakeRuntimeCfg{}
	st := newMemTopicStore(cfg)
	g := &fakeGuard{}
	clk := &fakeClock{t: time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)}
	aud := &spyAudit{}
	up := &spyUploadSigner{}
	wks := &fakeWorks{items: map[string]content.WorkSummary{}}
	pol := &fakeContentPolicy{
		blockedAuthors:  map[string][]string{},
		blockedKeywords: map[string][]string{},
	}
	cf := &memCacheFactory{}

	alice := access.Principal{AccountID: "acc-alice", UID: 1001}
	hostUser := access.Principal{AccountID: "acc-host", UID: 1002}
	admin := access.Principal{AccountID: "acc-admin", UID: 9001}
	blocked := access.Principal{AccountID: "acc-blocked", UID: 1003}

	accs := fakeAccounts{
		byID: map[string]AccountSummary{
			alice.AccountID:    {AccountID: alice.AccountID, UID: alice.UID, Roles: []string{"user"}},
			hostUser.AccountID: {AccountID: hostUser.AccountID, UID: hostUser.UID, Roles: []string{"user"}},
			admin.AccountID:    {AccountID: admin.AccountID, UID: admin.UID, Roles: []string{"admin"}},
			blocked.AccountID:  {AccountID: blocked.AccountID, UID: blocked.UID, Roles: []string{"user"}},
		},
		byUID: map[int64]AccountSummary{
			alice.UID:    {AccountID: alice.AccountID, UID: alice.UID, Roles: []string{"user"}},
			hostUser.UID: {AccountID: hostUser.AccountID, UID: hostUser.UID, Roles: []string{"user"}},
			admin.UID:    {AccountID: admin.AccountID, UID: admin.UID, Roles: []string{"admin"}},
			blocked.UID:  {AccountID: blocked.AccountID, UID: blocked.UID, Roles: []string{"user"}},
		},
	}
	profs := fakeProfiles{
		alice.AccountID:    {AccountID: alice.AccountID, UID: alice.UID, Username: "alice", Nickname: "Alice"},
		hostUser.AccountID: {AccountID: hostUser.AccountID, UID: hostUser.UID, Username: "curator", Nickname: "Curator"},
		admin.AccountID:    {AccountID: admin.AccountID, UID: admin.UID, Username: "rootadmin", Nickname: "Admin"},
		blocked.AccountID:  {AccountID: blocked.AccountID, UID: blocked.UID, Username: "spammer", Nickname: "Spammer"},
	}

	routes := fakeRoutes{}
	h := Handlers{
		Store:         st,
		Guard:         g,
		Responder:     stubResponder{},
		RuntimeCfg:    cfg,
		HotCache:      cf,
		ContentPolicy: pol,
		Works:         wks,
		Accounts:      accs,
		Profiles:      profs,
		PurposeUpload: up,
		Audit:         aud,
		Clock:         clk,
	}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register: %v", err)
	}
	mux := http.NewServeMux()
	for _, rt := range routes {
		mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	}

	return &testEnv{
		store:    st,
		guard:    g,
		clock:    clk,
		cfg:      cfg,
		audit:    aud,
		upload:   up,
		works:    wks,
		policy:   pol,
		cache:    cf,
		routes:   routes,
		mux:      mux,
		alice:    alice,
		hostUser: hostUser,
		admin:    admin,
		blocked:  blocked,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response body %q: %v", rec.Body.String(), err)
	}
	return env.Data
}

func TestTopicAutoCreationIdempotencyLookupAndCoverUpload(t *testing.T) {
	env := newTestEnv(t)
	env.guard.setViewer(&env.alice)

	// 1. Cover upload session uses purpose "topic-cover".
	upRec := env.doJSON(t, http.MethodPost, "/api/v1/topics/cover-upload-sessions", map[string]any{
		"contentType": "image/webp",
		"maxBytes":    2048000,
	})
	if upRec.Code != http.StatusCreated {
		t.Fatalf("cover upload status = %d, body=%s", upRec.Code, upRec.Body.String())
	}
	grant := decodeData[CoverUploadGrantDTO](t, upRec)
	if env.upload.lastPurpose != "topic-cover" || grant.Purpose != "topic-cover" || grant.AssetKey == "" {
		t.Fatalf("unexpected upload grant: %+v purpose=%q", grant, env.upload.lastPurpose)
	}

	// 2. Explicit create with fullwidth #Topic# wrapper normalizes via NFKC.
	createRec := env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name":     "＃Ｓｕｍｍｅｒ　Ｃｏｍｉｋｅｔ＃",
		"summary":  "Official Summer Comiket showcase",
		"cover":    grant.AssetKey,
		"category": "Anime",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create topic status = %d, body=%s", createRec.Code, createRec.Body.String())
	}
	created := decodeData[TopicDetailDTO](t, createRec)
	if created.Name != "Summer Comiket" || created.NormalizedName != "summer comiket" || created.Category != "anime" {
		t.Fatalf("unexpected created topic: %+v", created)
	}
	if created.Created == nil || !*created.Created {
		t.Fatalf("expected created=true on first call, got %+v", created.Created)
	}

	// 3. Re-posting same normalized name is idempotent (200 OK, same topicId).
	dupRec := env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name":    "#summer comiket#",
		"summary": "Should not overwrite existing summary",
	})
	if dupRec.Code != http.StatusOK {
		t.Fatalf("idempotent ensure status = %d, want 200, body=%s", dupRec.Code, dupRec.Body.String())
	}
	ensured := decodeData[TopicDetailDTO](t, dupRec)
	if ensured.TopicID != created.TopicID || ensured.Summary != "Official Summer Comiket showcase" {
		t.Fatalf("idempotent ensure mutated or forked topic: %+v", ensured)
	}
	if ensured.Created == nil || *ensured.Created {
		t.Fatalf("expected created=false on idempotent call")
	}

	// 4. GET /api/v1/topics/{topicRef} works with both topicId and normalizedName.
	env.guard.setViewer(nil)
	byID := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+created.TopicID, nil)
	if byID.Code != http.StatusOK || decodeData[TopicDetailDTO](t, byID).TopicID != created.TopicID {
		t.Fatalf("get by topicId failed: %d %s", byID.Code, byID.Body.String())
	}
	byName := env.doJSON(t, http.MethodGet, "/api/v1/topics/summer%20comiket", nil)
	if byName.Code != http.StatusOK || decodeData[TopicDetailDTO](t, byName).TopicID != created.TopicID {
		t.Fatalf("get by normalizedName failed: %d %s", byName.Code, byName.Body.String())
	}

	// 5. Cross-leaf topics.ensure@1 auto-creates missing tags and reuses existing ones.
	res, err := env.store.ExtractAndEnsure(t.Context(), "Check #Summer Comiket# and #New Cosplay#!", env.alice.AccountID, env.alice.UID)
	if err != nil || len(res.Topics) != 2 {
		t.Fatalf("ExtractAndEnsure: res=%+v err=%v", res, err)
	}
	if res.Topics[0].TopicID != created.TopicID || res.Topics[0].Created {
		t.Fatalf("expected existing topic reused, got %+v", res.Topics[0])
	}
	if !res.Topics[1].Created || res.Topics[1].NormalizedName != "new cosplay" {
		t.Fatalf("expected new topic auto-created, got %+v", res.Topics[1])
	}

	// 6. Search directory GET /api/v1/topics?q=cosplay
	listRec := env.doJSON(t, http.MethodGet, "/api/v1/topics?q=cosplay&page=1&pageSize=10", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list topics status = %d", listRec.Code)
	}
	listed := decodeData[[]TopicSummaryDTO](t, listRec)
	if len(listed) != 1 || listed[0].NormalizedName != "new cosplay" {
		t.Fatalf("unexpected search list: %+v", listed)
	}
}

func TestHostAuthorizationAndAdminAudit(t *testing.T) {
	env := newTestEnv(t)
	env.guard.setViewer(&env.alice)
	rec := env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{"name": "#DokiDoki Music#"})
	topic := decodeData[TopicDetailDTO](t, rec)

	// Non-host regular user cannot PATCH topic profile.
	env.guard.setViewer(&env.hostUser)
	forbidRec := env.doJSON(t, http.MethodPatch, "/api/v1/topics/"+topic.TopicID, map[string]any{
		"summary": "Unauthorized edit",
	})
	if forbidRec.Code != http.StatusForbidden {
		t.Fatalf("non-host PATCH status = %d, want 403", forbidRec.Code)
	}

	// Admin assigns hostUser (UID 1002) with admin.topics.manage permission.
	env.guard.setViewer(&env.admin)
	env.guard.setPermOK(false)
	noPerm := env.doJSON(t, http.MethodPut, "/api/v1/admin/topics/"+topic.TopicID+"/hosts/1002", nil)
	if noPerm.Code != http.StatusForbidden {
		t.Fatalf("assign host without perm status = %d, want 403", noPerm.Code)
	}

	env.guard.setPermOK(true)
	assignRec := env.doJSON(t, http.MethodPut, "/api/v1/admin/topics/"+topic.TopicID+"/hosts/1002", nil)
	if assignRec.Code != http.StatusOK {
		t.Fatalf("assign host status = %d, body=%s", assignRec.Code, assignRec.Body.String())
	}
	assigned := decodeData[TopicDetailDTO](t, assignRec)
	if len(assigned.Hosts) != 1 || assigned.Hosts[0].UID != 1002 || assigned.Hosts[0].User == nil || assigned.Hosts[0].User.Username != "curator" {
		t.Fatalf("unexpected assigned hosts: %+v", assigned.Hosts)
	}

	// Assigned host can now PATCH summary, category, cover, pinnedWorks, locked.
	env.guard.setViewer(&env.hostUser)
	patchRec := env.doJSON(t, http.MethodPatch, "/api/v1/topics/"+topic.TopicID, map[string]any{
		"summary":  "Curated music showcase",
		"category": "music",
		"locked":   true,
		"pinnedWorks": []map[string]any{
			{"workKind": "video", "workId": "vid-101"},
		},
	})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("host PATCH status = %d, body=%s", patchRec.Code, patchRec.Body.String())
	}
	patched := decodeData[TopicDetailDTO](t, patchRec)
	if patched.Summary != "Curated music showcase" || !patched.Locked || len(patched.PinnedWorks) != 1 || !patched.ViewerIsHost {
		t.Fatalf("unexpected patched topic: %+v", patched)
	}

	// Admin revokes hostUser.
	env.guard.setViewer(&env.admin)
	revokeRec := env.doJSON(t, http.MethodDelete, "/api/v1/admin/topics/"+topic.TopicID+"/hosts/1002", nil)
	if revokeRec.Code != http.StatusOK {
		t.Fatalf("revoke host status = %d, body=%s", revokeRec.Code, revokeRec.Body.String())
	}
	if len(decodeData[TopicDetailDTO](t, revokeRec).Hosts) != 0 {
		t.Fatalf("expected 0 hosts after revoke")
	}

	// Revoked user can no longer PATCH.
	env.guard.setViewer(&env.hostUser)
	afterRevoke := env.doJSON(t, http.MethodPatch, "/api/v1/topics/"+topic.TopicID, map[string]any{"summary": "nope"})
	if afterRevoke.Code != http.StatusForbidden {
		t.Fatalf("revoked host PATCH status = %d, want 403", afterRevoke.Code)
	}

	// Verify static audit actions for assign and revoke.
	actions := env.audit.actions()
	want := []string{"topics.host.assign", "topics.host.revoke"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Fatalf("audit actions = %v, want %v", actions, want)
	}
}

func TestTimelineCRUDOrderingAndAdminAudit(t *testing.T) {
	env := newTestEnv(t)
	env.guard.setViewer(&env.alice)
	topic := decodeData[TopicDetailDTO](t, env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{"name": "#Game Launch#"}))

	// Assign hostUser.
	env.guard.setViewer(&env.admin)
	env.guard.setPermOK(true)
	env.doJSON(t, http.MethodPut, "/api/v1/admin/topics/"+topic.TopicID+"/hosts/1002", nil)

	// Register a work for linkedWork hydration.
	env.works.items["video:vid-trailer"] = content.WorkSummary{
		Kind:            "video",
		ID:              "vid-trailer",
		Title:           "Official Launch Trailer",
		AuthorAccountID: env.alice.AccountID,
		AuthorUID:       env.alice.UID,
		Visibility:      "public",
		YouthApproved:   true,
	}

	// Regular user cannot create timeline event.
	env.guard.setViewer(&env.alice)
	if rec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+topic.TopicID+"/timeline", map[string]any{
		"title": "Unauthorized",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("regular user timeline POST = %d, want 403", rec.Code)
	}

	// Host creates two milestones.
	env.guard.setViewer(&env.hostUser)
	ev1Rec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+topic.TopicID+"/timeline", map[string]any{
		"title":          "Teaser Announced",
		"summary":        "First official teaser dropped.",
		"occurredAt":     "2026-06-01T08:00:00Z",
		"sortOrder":      1,
		"stageTag":       "announced",
		"linkedWorkKind": "video",
		"linkedWorkId":   "vid-trailer",
		"sourceUrl":      "https://news.example.test/teaser",
	})
	if ev1Rec.Code != http.StatusCreated {
		t.Fatalf("host create timeline status = %d, body=%s", ev1Rec.Code, ev1Rec.Body.String())
	}
	ev1 := decodeData[TimelineEventDTO](t, ev1Rec)

	// Admin creates a newer milestone, edits it, then deletes ev1 -> all 3 write audit entries!
	env.guard.setViewer(&env.admin)
	ev2Rec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+topic.TopicID+"/timeline", map[string]any{
		"title":      "Global Release",
		"summary":    "Servers live worldwide.",
		"occurredAt": "2026-06-15T12:00:00Z",
		"stageTag":   "released",
	})
	if ev2Rec.Code != http.StatusCreated {
		t.Fatalf("admin create timeline status = %d, body=%s", ev2Rec.Code, ev2Rec.Body.String())
	}
	ev2 := decodeData[TimelineEventDTO](t, ev2Rec)

	// List descending (default): ev2 then ev1 with hydrated linkedWork.
	descRec := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+topic.TopicID+"/timeline?order=desc", nil)
	desc := decodeData[[]TimelineEventDTO](t, descRec)
	if len(desc) != 2 || desc[0].EventID != ev2.EventID || desc[1].EventID != ev1.EventID {
		t.Fatalf("unexpected desc timeline: %+v", desc)
	}
	if desc[1].LinkedWork == nil || desc[1].LinkedWork.Title != "Official Launch Trailer" {
		t.Fatalf("expected hydrated linkedWork on ev1, got %+v", desc[1].LinkedWork)
	}

	// List ascending: ev1 then ev2.
	ascRec := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+topic.TopicID+"/timeline?order=asc", nil)
	asc := decodeData[[]TimelineEventDTO](t, ascRec)
	if len(asc) != 2 || asc[0].EventID != ev1.EventID || asc[1].EventID != ev2.EventID {
		t.Fatalf("unexpected asc timeline: %+v", asc)
	}

	// Admin PATCH ev2 and DELETE ev1.
	updRec := env.doJSON(t, http.MethodPatch, "/api/v1/topics/"+topic.TopicID+"/timeline/"+ev2.EventID, map[string]any{
		"title": "Global Release v1.0",
	})
	if updRec.Code != http.StatusOK || decodeData[TimelineEventDTO](t, updRec).Title != "Global Release v1.0" {
		t.Fatalf("admin timeline PATCH failed: %d %s", updRec.Code, updRec.Body.String())
	}
	delRec := env.doJSON(t, http.MethodDelete, "/api/v1/topics/"+topic.TopicID+"/timeline/"+ev1.EventID, nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("admin timeline DELETE = %d, want 204", delRec.Code)
	}

	actions := env.audit.actions()
	want := []string{"topics.host.assign", "topics.timeline.create", "topics.timeline.update", "topics.timeline.delete"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Fatalf("audit actions = %v, want %v", actions, want)
	}
}

func TestWorkAttachmentHotScoreHydrationBlockingAndTrendingCache(t *testing.T) {
	env := newTestEnv(t)
	env.cfg.set(`{"hotGravity": 1.6, "trendingCacheTtlSeconds": 120}`)

	env.guard.setViewer(&env.alice)
	hotTopic := decodeData[TopicDetailDTO](t, env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name":     "#Hot Anime#",
		"category": "anime",
	}))
	coolTopic := decodeData[TopicDetailDTO](t, env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name":     "#Cool Anime#",
		"category": "anime",
	}))

	now := env.clock.Now().UTC()
	env.works.items["video:v-hit"] = content.WorkSummary{
		Kind:            "video",
		ID:              "v-hit",
		Title:           "Mega Viral Episode",
		Summary:         "Top trending analysis",
		AuthorAccountID: env.alice.AccountID,
		AuthorUID:       env.alice.UID,
		Visibility:      "public",
		YouthApproved:   true,
		Popularity:      1200,
		CreatedAt:       now.Add(-30 * time.Minute).UnixMilli(),
	}
	env.works.items["moment:m-spam"] = content.WorkSummary{
		Kind:            "moment",
		ID:              "m-spam",
		Title:           "Spammy Post",
		AuthorAccountID: env.blocked.AccountID,
		AuthorUID:       env.blocked.UID,
		Visibility:      "public",
		YouthApproved:   true,
		Popularity:      50,
		CreatedAt:       now.Add(-10 * time.Minute).UnixMilli(),
	}
	env.works.items["article:a-old"] = content.WorkSummary{
		Kind:            "article",
		ID:              "a-old",
		Title:           "Older Review",
		AuthorAccountID: env.alice.AccountID,
		AuthorUID:       env.alice.UID,
		Visibility:      "public",
		YouthApproved:   true,
		Popularity:      30,
		CreatedAt:       now.Add(-48 * time.Hour).UnixMilli(),
	}
	env.works.items["video:v-private"] = content.WorkSummary{
		Kind:            "video",
		ID:              "v-private",
		Title:           "Private Draft",
		AuthorAccountID: env.alice.AccountID,
		AuthorUID:       env.alice.UID,
		Visibility:      "private",
		YouthApproved:   true,
	}

	// Private work cannot be attached.
	privRec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+hotTopic.TopicID+"/works", map[string]any{
		"workKind": "video",
		"workId":   "v-private",
	})
	if privRec.Code != http.StatusForbidden {
		t.Fatalf("private work attach status = %d, want 403", privRec.Code)
	}

	// Attach high-engagement recent video to hotTopic.
	att1 := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+hotTopic.TopicID+"/works", map[string]any{
		"workKind": "video",
		"workId":   "v-hit",
	})
	if att1.Code != http.StatusCreated {
		t.Fatalf("attach v-hit status = %d, body=%s", att1.Code, att1.Body.String())
	}
	res1 := decodeData[AttachWorkResultDTO](t, att1)
	if res1.TopicHotScore <= 0 || res1.TopicWorks != 1 {
		t.Fatalf("expected positive hotScore and 1 work, got %+v", res1)
	}

	// Attach blocked user's moment to hotTopic.
	env.guard.setViewer(&env.blocked)
	attSpam := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+hotTopic.TopicID+"/works", map[string]any{
		"workKind": "moment",
		"workId":   "m-spam",
	})
	if attSpam.Code != http.StatusCreated {
		t.Fatalf("attach m-spam status = %d", attSpam.Code)
	}

	// Attach older lower-engagement article to coolTopic.
	env.guard.setViewer(&env.alice)
	att2 := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+coolTopic.TopicID+"/works", map[string]any{
		"workKind": "article",
		"workId":   "a-old",
	})
	if att2.Code != http.StatusCreated {
		t.Fatalf("attach a-old status = %d", att2.Code)
	}
	res2 := decodeData[AttachWorkResultDTO](t, att2)
	if res1.TopicHotScore <= res2.TopicHotScore {
		t.Fatalf("expected hotTopic (%f) > coolTopic (%f)", res1.TopicHotScore, res2.TopicHotScore)
	}

	// GET /api/v1/topics/{topicRef}/works hydrates summaries and enforces blocking.content-policy@1!
	env.policy.blockedAuthors[env.alice.AccountID] = []string{env.blocked.AccountID}
	feedRec := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+hotTopic.TopicID+"/works?sort=hot", nil)
	if feedRec.Code != http.StatusOK {
		t.Fatalf("list topic works status = %d, body=%s", feedRec.Code, feedRec.Body.String())
	}
	feed := decodeData[[]TopicWorkItemDTO](t, feedRec)
	if len(feed) != 1 || feed[0].WorkID != "v-hit" || feed[0].Work == nil || feed[0].Work.Title != "Mega Viral Episode" {
		t.Fatalf("expected blocked author's moment filtered out and v-hit hydrated, got %+v", feed)
	}

	// GET /api/v1/topics/trending orders hotTopic ahead of coolTopic and caches via hotcache!
	loadsBefore := env.store.trendingLoad
	t1 := env.doJSON(t, http.MethodGet, "/api/v1/topics/trending?category=anime&limit=10", nil)
	t2 := env.doJSON(t, http.MethodGet, "/api/v1/topics/trending?category=anime&limit=10", nil)
	if t1.Code != http.StatusOK || t2.Code != http.StatusOK {
		t.Fatalf("trending status = %d / %d", t1.Code, t2.Code)
	}
	if env.store.trendingLoad != loadsBefore+1 {
		t.Fatalf("expected hotcache hit on second trending query: loads=%d want=%d", env.store.trendingLoad, loadsBefore+1)
	}
	trending := decodeData[[]TopicSummaryDTO](t, t1)
	if len(trending) != 2 || trending[0].TopicID != hotTopic.TopicID || trending[1].TopicID != coolTopic.TopicID {
		t.Fatalf("unexpected trending ordering: %+v", trending)
	}

	// Locked topic rejects work attachment by regular users with 409 Conflict.
	env.guard.setViewer(&env.admin)
	env.doJSON(t, http.MethodPatch, "/api/v1/topics/"+coolTopic.TopicID, map[string]any{"locked": true})
	env.guard.setViewer(&env.alice)
	lockedRec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+coolTopic.TopicID+"/works", map[string]any{
		"workKind": "video",
		"workId":   "v-hit",
	})
	if lockedRec.Code != http.StatusConflict {
		t.Fatalf("locked topic work attach status = %d, want 409", lockedRec.Code)
	}

	// Cross-leaf EnsureAndLinkWork skips locked topics and links unlocked/newly created topics.
	ensuredLink, err := env.store.EnsureAndLinkWork(
		t.Context(),
		[]string{"#Cool Anime#", "#Fresh Wave#"},
		"video",
		"v-hit",
		env.alice.AccountID,
		env.alice.UID,
		500,
		now.UnixMilli(),
	)
	if err != nil {
		t.Fatalf("EnsureAndLinkWork: %v", err)
	}
	if len(ensuredLink.Topics) != 2 || ensuredLink.LinkedCount != 1 {
		t.Fatalf("expected 2 topics ensured and 1 unlocked topic linked, got %+v", ensuredLink)
	}

	// Kind filtering & latest sort on GET /api/v1/topics/{topicRef}/works.
	env.policy.blockedAuthors[env.alice.AccountID] = nil
	kindRec := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+hotTopic.TopicID+"/works?kind=moment&sort=latest", nil)
	if kindRec.Code != http.StatusOK {
		t.Fatalf("kind filter status = %d", kindRec.Code)
	}
	kindItems := decodeData[[]TopicWorkItemDTO](t, kindRec)
	if len(kindItems) != 1 || kindItems[0].WorkKind != "moment" || kindItems[0].WorkID != "m-spam" {
		t.Fatalf("unexpected kind-filtered items: %+v", kindItems)
	}

	// Cover ownership mismatch on create/update returns 403 Forbidden.
	env.store.ownedCovers["topic-cover-foreign"] = env.admin.AccountID
	badCover := env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name":  "#Owned Cover Test#",
		"cover": "topic-cover-foreign",
	})
	if badCover.Code != http.StatusForbidden {
		t.Fatalf("foreign cover create status = %d, want 403", badCover.Code)
	}
}

func TestCrossGenreWorkKindsAttachAndFilter(t *testing.T) {
	env := newTestEnv(t)
	env.guard.setViewer(&env.alice)

	createRec := env.doJSON(t, http.MethodPost, "/api/v1/topics", map[string]any{
		"name": "#CrossGenreShowcase#",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create topic status = %d, want 201", createRec.Code)
	}
	topic := decodeData[TopicDetailDTO](t, createRec)

	newKinds := []string{
		api.WorkKindIllustration,
		api.WorkKindManga,
		api.WorkKindPhoto,
		api.WorkKindEntry,
		api.WorkKindPoll,
		api.WorkKindDebate,
	}
	for _, kind := range newKinds {
		workID := "w-" + kind
		env.works.items[kind+":"+workID] = content.WorkSummary{
			Kind:            kind,
			ID:              workID,
			Title:           "Sample " + kind,
			AuthorAccountID: env.alice.AccountID,
			AuthorUID:       env.alice.UID,
			Visibility:      "public",
			YouthApproved:   true,
			Popularity:      42,
			CreatedAt:       env.clock.Now().UnixMilli(),
		}

		attachRec := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+topic.TopicID+"/works", map[string]any{
			"workKind": kind,
			"workId":   workID,
		})
		if attachRec.Code != http.StatusCreated {
			t.Fatalf("attach %s status = %d, want 201 (body=%s)", kind, attachRec.Code, attachRec.Body.String())
		}

		listRec := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+topic.TopicID+"/works?kind="+kind, nil)
		if listRec.Code != http.StatusOK {
			t.Fatalf("list works kind=%s status = %d, want 200", kind, listRec.Code)
		}
		items := decodeData[[]TopicWorkItemDTO](t, listRec)
		if len(items) != 1 || items[0].WorkKind != kind || items[0].WorkID != workID {
			t.Fatalf("kind=%s list mismatch: %+v", kind, items)
		}
	}

	// Reject unsupported work kinds cleanly.
	badAttach := env.doJSON(t, http.MethodPost, "/api/v1/topics/"+topic.TopicID+"/works", map[string]any{
		"workKind": "unsupported_kind",
		"workId":   "w-bad",
	})
	if badAttach.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid workKind attach status = %d, want 422", badAttach.Code)
	}
	badQuery := env.doJSON(t, http.MethodGet, "/api/v1/topics/"+topic.TopicID+"/works?kind=unsupported_kind", nil)
	if badQuery.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid kind query status = %d, want 422", badQuery.Code)
	}
}
