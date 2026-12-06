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
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/contributions"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/federation/internal/engine"
)

type testGuard struct{ p access.Principal }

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
func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
}
func (testResponder) Decode(_ http.ResponseWriter, r *http.Request, dst any) bool {
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

type testRuntimeCfg struct {
	mu  sync.RWMutex
	raw []byte
}

func (c *testRuntimeCfg) Set(raw string) {
	c.mu.Lock()
	c.raw = []byte(raw)
	c.mu.Unlock()
}

func (c *testRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if ns != "federation" || len(c.raw) == 0 {
		return nil, 0, false, nil
	}
	return c.raw, 1, true, nil
}

type testAudit struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.mu.Lock()
	a.events = append(a.events, ev)
	a.mu.Unlock()
	return nil
}

type routeMux struct{ mux *http.ServeMux }

func (m routeMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type memStore struct {
	mu         sync.Mutex
	actors     map[string]api.ActorRecord
	byHandle   map[string]string
	followers  map[string]map[string]api.FollowerRecord
	activities map[string]api.ActivityRecord
	policies   map[string]api.DomainPolicy
}

func newMemStore() *memStore {
	return &memStore{
		actors:     make(map[string]api.ActorRecord),
		byHandle:   make(map[string]string),
		followers:  make(map[string]map[string]api.FollowerRecord),
		activities: make(map[string]api.ActivityRecord),
		policies:   make(map[string]api.DomainPolicy),
	}
}

func (s *memStore) UpsertActor(_ context.Context, in api.UpsertActorInput) (api.ActorRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lower := strings.ToLower(in.Handle)
	if owner, ok := s.byHandle[lower]; ok && owner != in.AccountID {
		return api.ActorRecord{}, api.ErrHandleTaken
	}
	rec := api.ActorRecord{
		AccountID:     in.AccountID,
		UID:           in.UID,
		Handle:        in.Handle,
		DisplayName:   in.DisplayName,
		Summary:       in.Summary,
		Enabled:       in.Enabled,
		PublicKeyPEM:  in.PublicKeyPEM,
		PrivateKeyPEM: in.PrivateKeyPEM,
		DID:           in.DID,
		CreatedAt:     in.Now,
		UpdatedAt:     in.Now,
	}
	s.actors[in.AccountID] = rec
	s.byHandle[lower] = in.AccountID
	return rec, nil
}
func (s *memStore) GetActorByAccount(_ context.Context, accountID string) (api.ActorRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.actors[accountID]
	return a, ok, nil
}
func (s *memStore) GetActorByHandle(_ context.Context, handle string) (api.ActorRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acctID, ok := s.byHandle[strings.ToLower(handle)]
	if !ok {
		return api.ActorRecord{}, false, nil
	}
	a, ok := s.actors[acctID]
	return a, ok, nil
}
func (s *memStore) UpsertFollower(_ context.Context, rec api.FollowerRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	lower := strings.ToLower(rec.LocalHandle)
	if s.followers[lower] == nil {
		s.followers[lower] = make(map[string]api.FollowerRecord)
	}
	s.followers[lower][rec.RemoteActorID] = rec
	return nil
}
func (s *memStore) RemoveFollower(_ context.Context, localHandle, remoteActorID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.followers[strings.ToLower(localHandle)], remoteActorID)
	return nil
}
func (s *memStore) ListFollowers(_ context.Context, localHandle string, _ int) ([]api.FollowerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.FollowerRecord
	for _, f := range s.followers[strings.ToLower(localHandle)] {
		out = append(out, f)
	}
	return out, nil
}
func (s *memStore) CountFollowers(_ context.Context, localHandle string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(len(s.followers[strings.ToLower(localHandle)])), nil
}
func (s *memStore) SaveActivity(_ context.Context, rec api.ActivityRecord) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.activities[rec.ActivityID]; exists {
		return false, nil
	}
	s.activities[rec.ActivityID] = rec
	return true, nil
}
func (s *memStore) ListOutboxActivities(_ context.Context, localHandle string, _ int) ([]api.ActivityRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.ActivityRecord
	for _, a := range s.activities {
		if strings.EqualFold(a.LocalHandle, localHandle) && a.Direction == api.DirectionOutbound {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *memStore) CountOutboxActivities(ctx context.Context, localHandle string) (int64, error) {
	items, err := s.ListOutboxActivities(ctx, localHandle, 100)
	return int64(len(items)), err
}
func (s *memStore) ListDomainPolicies(_ context.Context) ([]api.DomainPolicy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.DomainPolicy
	for _, p := range s.policies {
		out = append(out, p)
	}
	return out, nil
}
func (s *memStore) GetDomainPolicy(_ context.Context, domain string) (api.DomainPolicy, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.policies[strings.ToLower(domain)]
	return p, ok, nil
}
func (s *memStore) UpsertDomainPolicy(_ context.Context, p api.DomainPolicy) (api.DomainPolicy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Domain = strings.ToLower(p.Domain)
	s.policies[p.Domain] = p
	return p, nil
}
func (s *memStore) DeleteDomainPolicy(_ context.Context, domain string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := strings.ToLower(domain)
	if _, ok := s.policies[d]; !ok {
		return api.ErrNotFound
	}
	delete(s.policies, d)
	return nil
}
func (s *memStore) ExportAccountData(_ context.Context, accountID string) (api.ExportBundle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.actors[accountID]
	if !ok {
		return api.ExportBundle{}, nil
	}
	a.PrivateKeyPEM = ""
	return api.ExportBundle{Actor: &a}, nil
}
func (s *memStore) CleanupAccountData(_ context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.actors[accountID]; ok {
		delete(s.byHandle, strings.ToLower(a.Handle))
		delete(s.followers, strings.ToLower(a.Handle))
		delete(s.actors, accountID)
	}
	return nil
}

func TestFederationProtocolEndpointsHTTPSigAndDefederation(t *testing.T) {
	st := newMemStore()
	cfg := &testRuntimeCfg{}
	aud := &testAudit{}

	remotePub, remotePriv, err := engine.GenerateRSAKeyPairPEM(nil)
	if err != nil {
		t.Fatalf("GenerateRSAKeyPairPEM: %v", err)
	}
	blockedPub, blockedPriv, err := engine.GenerateRSAKeyPairPEM(nil)
	if err != nil {
		t.Fatalf("GenerateRSAKeyPairPEM 2: %v", err)
	}

	eng := engine.New(engine.Options{
		Store:      st,
		RuntimeCfg: cfg,
		KeyFetcher: func(_ context.Context, keyID string) (string, error) {
			if strings.Contains(keyID, "masto.example") {
				return remotePub, nil
			}
			if strings.Contains(keyID, "blocked.example") {
				return blockedPub, nil
			}
			return "", api.ErrInvalidSignature
		},
	})

	guard := &testGuard{p: access.Principal{AccountID: "acct-1", UID: 101}}
	mux := http.NewServeMux()
	h := Handlers{
		Store:      st,
		Engine:     eng,
		RuntimeCfg: cfg,
		Guard:      guard,
		Responder:  testResponder{},
		Audit:      aud,
	}
	if err := h.Register(routeMux{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. Disabled by default -> 503 federation.disabled
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/.well-known/webfinger?resource=acct:alice@doki.example", nil))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "federation.disabled") {
		t.Fatalf("expected 503 federation.disabled when disabled, got %d %s", w.Code, w.Body.String())
	}

	// 2. Enable federation + ATProto
	cfg.Set(`{"enabled":true,"instanceDomain":"doki.example","atprotoEnabled":true,"requireHTTPSignature":true}`)

	// 3. User opt-in via PUT /api/v1/me/federation
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/me/federation", bytes.NewBufferString(`{"enabled":true,"handle":"alice","displayName":"Alice","summary":"Creator"}`)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "did:web:doki.example:users:alice") || strings.Contains(w.Body.String(), "PRIVATE KEY") {
		t.Fatalf("PUT /api/v1/me/federation: status=%d body=%s", w.Code, w.Body.String())
	}

	// 4. WebFinger JRD
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/.well-known/webfinger?resource=acct:alice@doki.example", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "application/jrd+json") || !strings.Contains(w.Body.String(), "https://doki.example/api/v1/federation/actors/alice") {
		t.Fatalf("GET webfinger: %d ct=%s body=%s", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}

	// 5. ATProto DID & resolveHandle
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/.well-known/atproto-did", nil))
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "did:web:doki.example" {
		t.Fatalf("GET atproto-did: %d %q", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/xrpc/com.atproto.identity.resolveHandle?handle=alice.doki.example", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "did:web:doki.example:users:alice") {
		t.Fatalf("GET resolveHandle: %d %s", w.Code, w.Body.String())
	}

	// 6. ActivityPub Person Actor JSON-LD
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/federation/actors/alice", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "application/activity+json") || !strings.Contains(w.Body.String(), "publicKeyPem") {
		t.Fatalf("GET actor: %d ct=%s body=%s", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}

	// 7. Unsigned inbox POST rejected with 401 federation.invalid_signature
	followBody := []byte(`{"@context":"https://www.w3.org/ns/activitystreams","id":"https://masto.example/activities/1","type":"Follow","actor":"https://masto.example/users/bob","object":"https://doki.example/api/v1/federation/actors/alice"}`)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "https://doki.example/api/v1/federation/actors/alice/inbox", bytes.NewReader(followBody)))
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "federation.invalid_signature") {
		t.Fatalf("expected 401 invalid_signature on unsigned inbox, got %d %s", w.Code, w.Body.String())
	}

	// 8. Properly signed go-fed/httpsig POST accepted with 202 and adds follower!
	signedReq := httptest.NewRequest(http.MethodPost, "https://doki.example/api/v1/federation/actors/alice/inbox", bytes.NewReader(followBody))
	if err := SignRequest(signedReq, followBody, "https://masto.example/users/bob#main-key", remotePriv, time.Now().UTC()); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, signedReq)
	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted for valid httpsig inbox request, got %d %s", w.Code, w.Body.String())
	}

	// Verify followers collection now shows bob
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/federation/actors/alice/followers", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "https://masto.example/users/bob") {
		t.Fatalf("GET followers missing bob: %d %s", w.Code, w.Body.String())
	}

	// 9. Admin blocks blocked.example -> audited and signed inbox from blocked.example rejected with 403!
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/admin/federation/domains/blocked.example", bytes.NewBufferString(`{"action":"block","reason":"spam"}`)))
	if w.Code != http.StatusOK || len(aud.events) != 1 {
		t.Fatalf("PUT admin domain policy: %d audit=%d body=%s", w.Code, len(aud.events), w.Body.String())
	}

	blockedBody := []byte(`{"@context":"https://www.w3.org/ns/activitystreams","id":"https://blocked.example/activities/9","type":"Follow","actor":"https://blocked.example/users/spam","object":"https://doki.example/api/v1/federation/actors/alice"}`)
	blockedReq := httptest.NewRequest(http.MethodPost, "https://doki.example/api/v1/federation/actors/alice/inbox", bytes.NewReader(blockedBody))
	if err := SignRequest(blockedReq, blockedBody, "https://blocked.example/users/spam#main-key", blockedPriv, time.Now().UTC()); err != nil {
		t.Fatalf("SignRequest blocked: %v", err)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, blockedReq)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "federation.domain_blocked") {
		t.Fatalf("expected 403 federation.domain_blocked, got %d %s", w.Code, w.Body.String())
	}

	// 10. Publish activity + verify outbox + export NEVER includes private key + cleanup
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/me/federation/activities", bytes.NewBufferString(`{"content":"New video live!"}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/me/federation/activities: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/federation/actors/alice/outbox", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "New video live!") {
		t.Fatalf("GET outbox: %d %s", w.Code, w.Body.String())
	}

	exported, err := contributions.NewExportSource(st).Export(t.Context(), "acct-1")
	if err != nil || strings.Contains(string(exported), "PRIVATE KEY") {
		t.Fatalf("export failed or leaked private key: err=%v body=%s", err, string(exported))
	}
	if err := contributions.NewCleanupHook(st).AnonymizeAccount(t.Context(), "acct-1"); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if _, found, _ := st.GetActorByAccount(t.Context(), "acct-1"); found {
		t.Fatal("expected actor removed after cleanup")
	}
}
