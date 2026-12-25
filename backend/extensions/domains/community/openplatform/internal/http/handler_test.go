package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/openplatform/internal/dispatcher"
)

type testGuard struct {
	p access.Principal
}

func (g *testGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.p.AccountID == "" {
			next(w, r, nil)
			return
		}
		p := g.p
		next(w, r, &p)
	}
}
func (g *testGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g *testGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g *testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (testResponder) Decode(_ http.ResponseWriter, r *http.Request, dst any) bool {
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

type routeMux struct{ mux *http.ServeMux }

func (m routeMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type memStore struct {
	mu          sync.Mutex
	seq         int
	webhooks    map[string]api.WebhookRecord
	deliveries  map[string]api.WebhookDelivery
	bots        map[string]api.BotRecord
	invocations []api.BotCommandInvocation
	items       map[string]api.SyndicationRecord
}

func newMemStore() *memStore {
	return &memStore{
		webhooks:   make(map[string]api.WebhookRecord),
		deliveries: make(map[string]api.WebhookDelivery),
		bots:       make(map[string]api.BotRecord),
		items:      make(map[string]api.SyndicationRecord),
	}
}

func (s *memStore) nextID(p string) string {
	s.seq++
	return fmt.Sprintf("%s-%d", p, s.seq)
}

func (s *memStore) CreateWebhook(_ context.Context, in api.CreateWebhookInput) (api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cnt := 0
	for _, w := range s.webhooks {
		if w.OwnerType == in.OwnerType && w.OwnerID == in.OwnerID {
			cnt++
		}
	}
	if in.MaxAllowed > 0 && cnt >= in.MaxAllowed {
		return api.WebhookRecord{}, api.ErrLimitReached
	}
	rec := api.WebhookRecord{
		WebhookID:        s.nextID("wh"),
		OwnerType:        in.OwnerType,
		OwnerID:          in.OwnerID,
		CreatorAccountID: in.CreatorAccountID,
		Name:             in.Name,
		TargetURL:        in.TargetURL,
		Events:           slices.Clone(in.Events),
		SigningSecret:    in.SigningSecret,
		Enabled:          in.Enabled,
		CreatedAt:        in.Now,
		UpdatedAt:        in.Now,
	}
	s.webhooks[rec.WebhookID] = rec
	return rec, nil
}
func (s *memStore) ListWebhooks(_ context.Context, ownerType, ownerID string) ([]api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.WebhookRecord
	for _, w := range s.webhooks {
		if w.OwnerType == ownerType && w.OwnerID == ownerID {
			out = append(out, w)
		}
	}
	return out, nil
}
func (s *memStore) ListAdminWebhooks(_ context.Context, q api.AdminListWebhooksQuery) ([]api.WebhookRecord, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.WebhookRecord
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	for _, w := range s.webhooks {
		if q.OwnerType != "" && q.OwnerType != "all" && w.OwnerType != q.OwnerType {
			continue
		}
		if q.Enabled != nil && w.Enabled != *q.Enabled {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(w.Name+" "+w.TargetURL+" "+w.OwnerID), needle) {
			continue
		}
		out = append(out, w)
	}
	return out, int64(len(out)), nil
}
func (s *memStore) AdminUpdateWebhookEnabled(_ context.Context, id string, enabled bool, now int64) (api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[id]
	if !ok {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	w.Enabled = enabled
	w.UpdatedAt = now
	s.webhooks[id] = w
	return w, nil
}
func (s *memStore) GetWebhook(_ context.Context, id string) (api.WebhookRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[id]
	return w, ok, nil
}
func (s *memStore) UpdateWebhook(_ context.Context, id, ownerType, ownerID string, in api.UpdateWebhookInput) (api.WebhookRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[id]
	if !ok || w.OwnerType != ownerType || w.OwnerID != ownerID {
		return api.WebhookRecord{}, api.ErrNotFound
	}
	if in.Name != nil {
		w.Name = *in.Name
	}
	if in.TargetURL != nil {
		w.TargetURL = *in.TargetURL
	}
	if in.HasEvents {
		w.Events = slices.Clone(in.Events)
	}
	if in.Enabled != nil {
		w.Enabled = *in.Enabled
	}
	w.UpdatedAt = in.Now
	s.webhooks[id] = w
	return w, nil
}
func (s *memStore) DeleteWebhook(_ context.Context, id, ownerType, ownerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.webhooks[id]
	if !ok || w.OwnerType != ownerType || w.OwnerID != ownerID {
		return api.ErrNotFound
	}
	delete(s.webhooks, id)
	return nil
}
func (s *memStore) CreateDelivery(_ context.Context, d api.WebhookDelivery) (api.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.DeliveryID == "" {
		d.DeliveryID = s.nextID("del")
	}
	s.deliveries[d.DeliveryID] = d
	return d, nil
}
func (s *memStore) GetDelivery(_ context.Context, id string) (api.WebhookDelivery, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.deliveries[id]
	return d, ok, nil
}
func (s *memStore) UpdateDeliveryAttempt(_ context.Context, id, status string, attempts, statusCode int, latencyMs int64, outcomeCode string, nextRetryAt, deliveredAt *int64, now int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.deliveries[id]
	d.Status = status
	d.Attempts = attempts
	d.StatusCode = statusCode
	d.LatencyMs = latencyMs
	d.OutcomeCode = outcomeCode
	d.NextRetryAt = nextRetryAt
	d.DeliveredAt = deliveredAt
	d.UpdatedAt = now
	s.deliveries[id] = d
	return nil
}
func (s *memStore) ListDeliveries(_ context.Context, webhookID string, _ int) ([]api.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.WebhookDelivery
	for _, d := range s.deliveries {
		if d.WebhookID == webhookID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (s *memStore) CreateBot(_ context.Context, in api.CreateBotInput) (api.BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.bots {
		if strings.EqualFold(b.Handle, in.Handle) {
			return api.BotRecord{}, api.ErrDuplicate
		}
	}
	rec := api.BotRecord{
		BotID:           s.nextID("bot"),
		Handle:          in.Handle,
		Name:            in.Name,
		Summary:         in.Summary,
		CallbackURL:     in.CallbackURL,
		SigningSecret:   in.SigningSecret,
		AllowedCommands: slices.Clone(in.AllowedCommands),
		Active:          in.Active,
		CreatedBy:       in.CreatedBy,
		CreatedAt:       in.Now,
		UpdatedAt:       in.Now,
	}
	s.bots[rec.BotID] = rec
	return rec, nil
}
func (s *memStore) ListBots(_ context.Context, activeOnly bool) ([]api.BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.BotRecord
	for _, b := range s.bots {
		if !activeOnly || b.Active {
			out = append(out, b)
		}
	}
	return out, nil
}
func (s *memStore) GetBot(_ context.Context, id string) (api.BotRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bots[id]
	return b, ok, nil
}
func (s *memStore) UpdateBot(_ context.Context, id string, in api.UpdateBotInput) (api.BotRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.bots[id]
	if !ok {
		return api.BotRecord{}, api.ErrNotFound
	}
	if in.Name != nil {
		b.Name = *in.Name
	}
	if in.Active != nil {
		b.Active = *in.Active
	}
	if in.SigningSecret != nil {
		b.SigningSecret = *in.SigningSecret
	}
	s.bots[id] = b
	return b, nil
}
func (s *memStore) DeleteBot(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.bots[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.bots, id)
	return nil
}
func (s *memStore) RecordBotInvocation(_ context.Context, inv api.BotCommandInvocation) (api.BotCommandInvocation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if inv.InvocationID == "" {
		inv.InvocationID = s.nextID("inv")
	}
	s.invocations = append(s.invocations, inv)
	return inv, nil
}
func (s *memStore) UpsertSyndicationItem(_ context.Context, rec api.SyndicationRecord) (api.SyndicationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec.ItemID == "" {
		rec.ItemID = s.nextID("feed")
	}
	s.items[rec.ItemID] = rec
	return rec, nil
}
func (s *memStore) ListSyndicationItems(_ context.Context, scope, scopeRef string, _ int) ([]api.SyndicationRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.SyndicationRecord
	for _, it := range s.items {
		if it.Scope == scope && it.ScopeRef == scopeRef {
			out = append(out, it)
		}
	}
	return out, nil
}
func (s *memStore) ListAdminSyndicationItems(_ context.Context, q api.AdminListFeedItemsQuery) ([]api.SyndicationRecord, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.SyndicationRecord
	needle := strings.ToLower(strings.TrimSpace(q.Query))
	for _, it := range s.items {
		if q.Scope != "" && q.Scope != "all" && it.Scope != q.Scope {
			continue
		}
		if q.ScopeRef != "" && it.ScopeRef != q.ScopeRef {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(it.Title+" "+it.Summary+" "+it.ScopeRef), needle) {
			continue
		}
		out = append(out, it)
	}
	return out, int64(len(out)), nil
}
func (s *memStore) DeleteSyndicationItem(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[id]; !ok {
		return api.ErrNotFound
	}
	delete(s.items, id)
	return nil
}
func (s *memStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var hooks []api.WebhookRecord
	for _, w := range s.webhooks {
		if w.OwnerType == api.OwnerCreator && w.OwnerID == accountID {
			hooks = append(hooks, w)
		}
	}
	var invs []api.BotCommandInvocation
	for _, inv := range s.invocations {
		if inv.ActorAccountID == accountID {
			invs = append(invs, inv)
		}
	}
	return api.ExportBundle{Webhooks: hooks, Invocations: invs}, nil
}
func (s *memStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, w := range s.webhooks {
		if w.OwnerType == api.OwnerCreator && w.OwnerID == accountID {
			delete(s.webhooks, id)
		}
	}
	s.invocations = nil
	return nil
}

type testCircleAuthority struct{}

func (testCircleAuthority) CheckCircleAdmin(_ context.Context, id, accountID string) (bool, bool, error) {
	if id == "broken" {
		return false, false, fmt.Errorf("lookup failed")
	}
	return id == "circle-9", accountID == "acct-1" || accountID == "admin", nil
}

func TestOpenPlatformHTTPFlowsFeedsExportAndCleanup(t *testing.T) {
	st := newMemStore()
	disp := dispatcher.New(dispatcher.Options{
		Store: st,
		Poster: func(_ context.Context, _ string, _ map[string]string, _ []byte, _ time.Duration) (int, string, error) {
			return 200, "accepted", nil
		},
	})
	guard := &testGuard{p: access.Principal{AccountID: "acct-1", UID: 1001}}
	mux := http.NewServeMux()
	h := Handlers{
		Circles:    testCircleAuthority{},
		Store:      st,
		Dispatcher: disp,
		Guard:      guard,
		Responder:  testResponder{},
	}
	if err := h.Register(routeMux{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. Create creator webhook -> returns signingSecret once
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/webhooks", bytes.NewBufferString(`{"name":"Notify","targetUrl":"https://hooks.example.com/v1","events":["video.published","ping"]}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/me/webhooks: status=%d body=%s", w.Code, w.Body.String())
	}
	var createHook struct {
		Data createWebhookResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createHook); err != nil {
		t.Fatalf("decode webhook: %v", err)
	}
	hookID := createHook.Data.Webhook.ID
	secret := createHook.Data.SigningSecret
	if hookID == "" || !strings.HasPrefix(secret, "whsec_") {
		t.Fatalf("unexpected webhook creation: %+v", createHook.Data)
	}

	// 2. List webhooks NEVER leaks signingSecret
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/me/webhooks", nil))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), secret) {
		t.Fatalf("GET /api/v1/me/webhooks leaked secret or failed: %d %s", w.Code, w.Body.String())
	}

	// 3. Test ping + list deliveries
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/webhooks/"+hookID+"/test", nil))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST test ping: status=%d body=%s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/me/webhooks/"+hookID+"/deliveries", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"succeeded"`) {
		t.Fatalf("GET deliveries: status=%d body=%s", w.Code, w.Body.String())
	}

	// 4. Circle webhooks CRUD
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/circles/circle-9/webhooks", bytes.NewBufferString(`{"name":"Circle Hook","targetUrl":"https://hooks.example.com/circle","events":["circle.post.created"]}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST circle webhook: %d %s", w.Code, w.Body.String())
	}

	// 5. Official bot create + public list + slash command invoke
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/admin/bots", bytes.NewBufferString(`{"handle":"dokibot","name":"DokiBot","description":"Official assistant","allowedCommands":["help","ping"]}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/admin/bots: %d %s", w.Code, w.Body.String())
	}
	var createBot struct {
		Data createBotResponse `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &createBot)
	botID := createBot.Data.Bot.ID

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/bots", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "dokibot") {
		t.Fatalf("GET /api/v1/bots: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/bots/"+botID+"/commands", bytes.NewBufferString(`{"command":"help","contextType":"circle","contextId":"circle-9"}`)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "commands=help,ping") {
		t.Fatalf("POST bot command: %d %s", w.Code, w.Body.String())
	}

	// 6. Seed feed item + fetch RSS/Atom/JSON + ETag 304
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/admin/feeds/items", bytes.NewBufferString(`{"scope":"tag","scopeRef":"anime","title":"Spring Premiere","summary":"Highlights","linkPath":"/video/kv1"}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST admin feed item: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/feeds/tags/anime/rss", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "application/rss+xml") || w.Header().Get("ETag") == "" {
		t.Fatalf("GET tag RSS feed: %d ct=%s etag=%s", w.Code, w.Header().Get("Content-Type"), w.Header().Get("ETag"))
	}
	etag := w.Header().Get("ETag")

	req304 := httptest.NewRequest(http.MethodGet, "/api/v1/feeds/tags/anime/rss", nil)
	req304.Header.Set("If-None-Match", etag)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req304)
	if w.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", w.Code)
	}

	// 7. DataExport never leaks signing secret, cleanup clears creator webhooks
	exported, err := contributions.NewExportSource(st).Export(t.Context(), "acct-1")
	if err != nil || strings.Contains(string(exported), secret) {
		t.Fatalf("export failed or leaked secret: err=%v body=%s", err, string(exported))
	}
	if err := contributions.NewCleanupHook(st).AnonymizeAccount(t.Context(), "acct-1"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	remaining, _ := st.ListWebhooks(t.Context(), api.OwnerCreator, "acct-1")
	if len(remaining) != 0 {
		t.Fatalf("expected 0 webhooks after cleanup, got %d", len(remaining))
	}
}

func TestCircleWebhookMissingAuthorityFailsClosed(t *testing.T) {
	st := newMemStore()
	mux := http.NewServeMux()
	h := Handlers{Store: st, Guard: &testGuard{p: access.Principal{AccountID: "foreign"}}, Responder: testResponder{}}
	if err := h.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		path := "/api/v1/circles/c-1/webhooks"
		if method == http.MethodDelete {
			path += "/w-1"
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(`{"name":"test","targetUrl":"https://hooks.example.com","events":["circle.post.created"]}`)))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("%s without circle authority returned %d", method, w.Code)
		}
	}
	if len(st.webhooks) != 0 {
		t.Error("unverified subscription persisted")
	}
}

func TestCircleWebhookAdministration(t *testing.T) {
	st := newMemStore()
	g := &testGuard{p: access.Principal{AccountID: "admin"}}
	h := Handlers{Store: st, Circles: testCircleAuthority{}, Guard: g, Responder: testResponder{}}
	mux := http.NewServeMux()
	if err := h.Register(routeMux{mux: mux}); err != nil {
		t.Fatal(err)
	}
	send := func(method, id, hook string, want int) string {
		t.Helper()
		path := "/api/v1/circles/" + id + "/webhooks"
		if hook != "" {
			path += "/" + hook
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(`{"name":"test","targetUrl":"https://hooks.example.com","events":["circle.post.created"]}`)))
		if w.Code != want {
			t.Errorf("%s %s status=%d want=%d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	created := send(http.MethodPost, "circle-9", "", 201)
	var result transport.Envelope[createWebhookResponse]
	if err := json.Unmarshal([]byte(created), &result); err != nil {
		t.Fatal(err)
	}
	wh := result.Data.Webhook.ID
	if wh == "" || result.Data.SigningSecret == "" {
		t.Fatal("missing id or secret")
	}
	for _, tc := range []struct {
		circle, user string
		status       int
	}{
		{"missing", "admin", 404}, {"broken", "admin", 503}, {"circle-9", "stranger", 403},
	} {
		g.p.AccountID = tc.user
		send(http.MethodPost, tc.circle, "", tc.status)
		send(http.MethodGet, tc.circle, "", tc.status)
		send(http.MethodDelete, tc.circle, wh, tc.status)
	}
	g.p.AccountID = "acct-1"
	list := send(http.MethodGet, "circle-9", "", 200)
	if !strings.Contains(list, wh) || strings.Contains(list, result.Data.SigningSecret) {
		t.Error("shared list missing webhook or disclosed secret")
	}
	if !strings.Contains(created, `"creatorAccountId":"admin"`) || !strings.Contains(list, `"creatorAccountId":"admin"`) {
		t.Errorf("circle webhook DTO missing creatorAccountId for admin audit/cleanup:\ncreated=%s\nlist=%s", created, list)
	}
	foreign, err := st.CreateWebhook(t.Context(), api.CreateWebhookInput{OwnerType: api.OwnerCircle, OwnerID: "foreign", CreatorAccountID: g.p.AccountID})
	if err != nil {
		t.Fatal(err)
	}
	send(http.MethodDelete, "circle-9", foreign.WebhookID, 404)
	send(http.MethodDelete, "circle-9", wh, 204)
	if len(st.webhooks) != 1 || st.webhooks[foreign.WebhookID].OwnerID != "foreign" {
		t.Error("deleted outside authorized circle or created an unauthorized hook")
	}
}
