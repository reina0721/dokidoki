package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	captchacontract "github.com/reina0721/dokidoki/backend/contracts/infra/captcha"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/antifraud"
	captchaguard "github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/captcha"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/riskcontrol/internal/registry"
)

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

type testGuard struct {
	principal *access.Principal
	perms     []string
}

func (g *testGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
}

func (g *testGuard) RequirePermission(perm string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g.perms = append(g.perms, perm)
		var p access.Principal
		if g.principal != nil {
			p = *g.principal
		}
		next(w, r, p)
	}
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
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

func (testResponder) Decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type testMux struct{ mux *http.ServeMux }

func (m *testMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type testAudit struct{ events []audit.Event }

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type testVerifier struct {
	validToken string
	err        error
}

func (v *testVerifier) Verify(_ context.Context, req captchacontract.VerifyRequest) (captchacontract.VerifyResult, error) {
	if v.err != nil {
		return captchacontract.VerifyResult{}, v.err
	}
	if req.Token == v.validToken {
		return captchacontract.VerifyResult{Passed: true, Provider: "builtin", Score: 1.0}, nil
	}
	return captchacontract.VerifyResult{Passed: false, Provider: "builtin", Reason: "invalid_signature"}, nil
}

type testRuntimeCfg struct{ raw []byte }

func (r testRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != "riskcontrol" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type fakeStore struct {
	mu          sync.Mutex
	events      []api.TelemetryEvent
	incidents   map[string]api.Incident
	claimed     map[string]bool
	quarantined map[string]api.QuarantinedActor
	seq         int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		incidents:   make(map[string]api.Incident),
		claimed:     make(map[string]bool),
		quarantined: make(map[string]api.QuarantinedActor),
	}
}

func (s *fakeStore) InsertTelemetryEvents(_ context.Context, events []api.TelemetryEvent) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(events))
	for _, ev := range events {
		s.seq++
		ev.EventID = fmt.Sprintf("ev-%d", s.seq)
		s.events = append(s.events, ev)
		ids = append(ids, ev.EventID)
	}
	return ids, nil
}

func (s *fakeStore) ListTelemetryEvents(_ context.Context, sinceMillis, untilMillis int64, limit int) ([]api.TelemetryEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []api.TelemetryEvent
	for _, ev := range s.events {
		if ev.OccurredAt >= sinceMillis && ev.OccurredAt <= untilMillis {
			out = append(out, ev)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (s *fakeStore) UpsertDetectedIncident(_ context.Context, inc api.Incident) (api.Incident, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	if inc.IncidentID == "" {
		inc.IncidentID = fmt.Sprintf("inc-%d", s.seq)
	}
	s.incidents[inc.IncidentID] = inc
	return inc, true, nil
}

func (s *fakeStore) GetIncident(_ context.Context, incidentID string) (api.Incident, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inc, ok := s.incidents[incidentID]
	return inc, ok, nil
}

func (s *fakeStore) ListIncidents(_ context.Context, filter api.IncidentFilter) ([]api.Incident, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := slices.Sorted(maps.Keys(s.incidents))
	var rows []api.Incident
	for _, k := range keys {
		inc := s.incidents[k]
		if filter.Status != "" && inc.Status != filter.Status {
			continue
		}
		if filter.Kind != "" && inc.Kind != filter.Kind {
			continue
		}
		rows = append(rows, inc)
	}
	return rows, int64(len(rows)), nil
}

func (s *fakeStore) ClaimIncidentRollback(_ context.Context, incidentID string, nowMillis int64) (api.Incident, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inc, ok := s.incidents[incidentID]
	if !ok {
		return api.Incident{}, false, api.ErrNotFound
	}
	if inc.Status == api.IncidentStatusRolledBack && inc.RollbackApplied {
		return inc, true, nil
	}
	if inc.Status != api.IncidentStatusDetected {
		return api.Incident{}, false, api.ErrInvalidState
	}
	if s.claimed[incidentID] {
		return api.Incident{}, false, api.ErrConflict
	}
	s.claimed[incidentID] = true
	inc.UpdatedAt = nowMillis
	s.incidents[incidentID] = inc
	return inc, false, nil
}

func (s *fakeStore) CompleteIncidentRollback(_ context.Context, incidentID string, delta int64, hookKind, actorID, note string, nowMillis int64) (api.Incident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inc := s.incidents[incidentID]
	s.claimed[incidentID] = false
	inc.Status = api.IncidentStatusRolledBack
	inc.RollbackApplied = true
	inc.RollbackDelta = delta
	inc.RollbackHookKind = hookKind
	ts := nowMillis
	inc.ResolvedAt = &ts
	inc.ResolvedBy = actorID
	inc.ResolutionNote = note
	inc.UpdatedAt = nowMillis
	s.incidents[incidentID] = inc
	return inc, nil
}

func (s *fakeStore) ReleaseIncidentRollbackClaim(_ context.Context, incidentID string, nowMillis int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.claimed[incidentID] = false
	if inc, ok := s.incidents[incidentID]; ok {
		inc.UpdatedAt = nowMillis
		s.incidents[incidentID] = inc
	}
	return nil
}

func (s *fakeStore) DismissIncident(_ context.Context, incidentID, actorID, note string, nowMillis int64) (api.Incident, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inc, ok := s.incidents[incidentID]
	if !ok {
		return api.Incident{}, api.ErrNotFound
	}
	if inc.Status != api.IncidentStatusDetected {
		return api.Incident{}, api.ErrInvalidState
	}
	inc.Status = api.IncidentStatusDismissed
	ts := nowMillis
	inc.ResolvedAt = &ts
	inc.ResolvedBy = actorID
	inc.ResolutionNote = note
	inc.UpdatedAt = nowMillis
	s.incidents[incidentID] = inc
	return inc, nil
}

func (s *fakeStore) UpsertQuarantinedActor(_ context.Context, actor api.QuarantinedActor) (api.QuarantinedActor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.quarantined[actor.ActorKey] = actor
	return actor, nil
}

func (s *fakeStore) IsAnyActorQuarantined(_ context.Context, actorKeys []string, nowMillis int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range actorKeys {
		if actor, ok := s.quarantined[k]; ok && (actor.ExpiresAt == nil || *actor.ExpiresAt > nowMillis) {
			return true, nil
		}
	}
	return false, nil
}

func (s *fakeStore) ListQuarantinedActors(_ context.Context, filter api.QuarantinedFilter) ([]api.QuarantinedActor, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := slices.Sorted(maps.Keys(s.quarantined))
	var rows []api.QuarantinedActor
	for _, k := range keys {
		actor := s.quarantined[k]
		if filter.ActorKind != "" && actor.ActorKind != filter.ActorKind {
			continue
		}
		rows = append(rows, actor)
	}
	return rows, int64(len(rows)), nil
}

func (s *fakeStore) DeleteQuarantinedActor(_ context.Context, actorKey string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.quarantined[actorKey]; !ok {
		return false, nil
	}
	delete(s.quarantined, actorKey)
	return true, nil
}

func TestCaptchaChallengeVerifyAndTelemetryEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	st := newFakeStore()
	verifier := &testVerifier{validToken: "good-token"}
	cfg := testRuntimeCfg{raw: []byte(`{"enabled":true,"loginFailMaxPerWindow":2,"riskScoreThreshold":0.70}`)}

	eng, err := captchaguard.NewGuardEngine(captchaguard.Options{
		Verifier:   verifier,
		RuntimeCfg: cfg,
		Clock:      testClock{now: now},
		Quarantine: st,
	})
	if err != nil {
		t.Fatalf("NewGuardEngine: %v", err)
	}

	mux := http.NewServeMux()
	h := Handlers{
		Store:         st,
		CaptchaEngine: eng,
		RuntimeCfg:    cfg,
		Guard:         &testGuard{principal: &access.Principal{AccountID: "user-1"}},
		Responder:     testResponder{},
		Clock:         testClock{now: now},
	}
	if err := h.Register(&testMux{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. Challenge before velocity burst -> required=false.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/risk/captcha/challenge", strings.NewReader(`{"action":"login_fail"}`))
	req.RemoteAddr = "198.51.100.7:1234"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("challenge status=%d body=%s", w.Code, w.Body.String())
	}
	var env1 struct {
		Data CaptchaChallengeDTO `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env1); err != nil || env1.Data.Required || env1.Data.Nonce == "" {
		t.Fatalf("unexpected challenge1: %+v err=%v", env1.Data, err)
	}

	// 2. Ingest 2 login_fail events via POST /api/v1/risk/events -> raises velocity!
	evReq := httptest.NewRequest(http.MethodPost, "/api/v1/risk/events", strings.NewReader(`{"events":[{"kind":"login_fail","targetKind":"account","targetId":"user-1"},{"kind":"login_fail","targetKind":"account","targetId":"user-1"}]}`))
	evReq.RemoteAddr = "198.51.100.7:1234"
	evReq.Header.Set("User-Agent", "TestClient/1.0")
	evW := httptest.NewRecorder()
	mux.ServeHTTP(evW, evReq)
	if evW.Code != http.StatusCreated {
		t.Fatalf("events status=%d body=%s", evW.Code, evW.Body.String())
	}

	// 3. Challenge after velocity burst -> required=true!
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/risk/captcha/challenge", strings.NewReader(`{"action":"login_fail"}`))
	req2.RemoteAddr = "198.51.100.7:1234"
	w2 := httptest.NewRecorder()
	mux.ServeHTTP(w2, req2)
	var env2 struct {
		Data CaptchaChallengeDTO `json:"data"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &env2); err != nil || !env2.Data.Required {
		t.Fatalf("expected required=true after velocity events, got %+v", env2.Data)
	}

	// 4. Verify with bad token -> 403 riskcontrol.captcha_verification_failed.
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/risk/captcha/verify", strings.NewReader(`{"action":"login_fail","token":"bad-token"}`))
	badReq.RemoteAddr = "198.51.100.7:1234"
	badW := httptest.NewRecorder()
	mux.ServeHTTP(badW, badReq)
	if badW.Code != http.StatusForbidden {
		t.Fatalf("bad verify status=%d body=%s", badW.Code, badW.Body.String())
	}

	// 5. Verify with good token + issued nonce -> 200 with short-lived passTicket!
	body := fmt.Sprintf(`{"action":"login_fail","token":"good-token","nonce":%q}`, env2.Data.Nonce)
	okReq := httptest.NewRequest(http.MethodPost, "/api/v1/risk/captcha/verify", strings.NewReader(body))
	okReq.RemoteAddr = "198.51.100.7:1234"
	okW := httptest.NewRecorder()
	mux.ServeHTTP(okW, okReq)
	if okW.Code != http.StatusOK {
		t.Fatalf("verify status=%d body=%s", okW.Code, okW.Body.String())
	}
	var verifyEnv struct {
		Data CaptchaVerifyDTO `json:"data"`
	}
	if err := json.Unmarshal(okW.Body.Bytes(), &verifyEnv); err != nil || !verifyEnv.Data.Verified || verifyEnv.Data.PassTicket == "" {
		t.Fatalf("unexpected verify response: %+v err=%v", verifyEnv.Data, err)
	}

	// 6. Pass ticket unlocks sessionguard CaptchaGuard!
	allowed, required, err := eng.Check(context.Background(), "login_fail", "198.51.100.7", "user-1", verifyEnv.Data.PassTicket)
	if err != nil || !allowed || !required {
		t.Fatalf("passTicket redemption failed: allowed=%v required=%v err=%v", allowed, required, err)
	}
}

func TestAdminIncidentsRollbackDismissAndQuarantineEndpoints(t *testing.T) {
	now := time.Date(2026, 12, 6, 19, 0, 0, 0, time.UTC)
	st := newFakeStore()
	_, _, _ = st.UpsertDetectedIncident(context.Background(), api.Incident{
		IncidentID:         "inc-rb-1",
		Kind:               api.IncidentKindFakeViews,
		TargetKind:         "video",
		TargetID:           "vid-1",
		EstimatedFakeDelta: 120,
		SuspectAccountIDs:  []string{"bot-1"},
		Confidence:         0.94,
		Status:             api.IncidentStatusDetected,
		WindowStart:        now.Add(-time.Hour).UnixMilli(),
		WindowEnd:          now.UnixMilli(),
		DetectedAt:         now.UnixMilli(),
		UpdatedAt:          now.UnixMilli(),
	})
	_, _, _ = st.UpsertDetectedIncident(context.Background(), api.Incident{
		IncidentID:         "inc-dis-2",
		Kind:               api.IncidentKindFakeLikes,
		TargetKind:         "video",
		TargetID:           "vid-2",
		EstimatedFakeDelta: 15,
		Confidence:         0.62,
		Status:             api.IncidentStatusDetected,
		DetectedAt:         now.UnixMilli(),
		UpdatedAt:          now.UnixMilli(),
	})
	_, _ = st.UpsertQuarantinedActor(context.Background(), api.QuarantinedActor{
		ActorKey:      "account:bot-1",
		ActorKind:     api.ActorKindAccount,
		AccountID:     "bot-1",
		Reason:        "antifraud:fake_views",
		IncidentID:    "inc-rb-1",
		RiskScore:     0.94,
		QuarantinedAt: now.UnixMilli(),
		UpdatedAt:     now.UnixMilli(),
	})

	hookCalls := 0
	hooks := registry.NewRollbackHooks()
	_ = hooks.AddCounterRollbackHook(content.CounterRollbackHook{
		Kind: "video.views",
		Rollback: func(_ context.Context, targetID string, delta int64, _ string) error {
			hookCalls++
			if targetID != "vid-1" || delta != 120 {
				t.Errorf("unexpected rollback args: target=%s delta=%d", targetID, delta)
			}
			return nil
		},
	})
	afSvc := &antifraud.Service{
		Store: st,
		Hooks: hooks.Seal(),
		Clock: testClock{now: now},
	}

	aud := &testAudit{}
	guard := &testGuard{principal: &access.Principal{AccountID: "admin-uuid"}}
	mux := http.NewServeMux()
	h := Handlers{
		Store:     st,
		AntiFraud: afSvc,
		Guard:     guard,
		Responder: testResponder{},
		Audit:     aud,
		Clock:     testClock{now: now},
	}
	if err := h.Register(&testMux{mux: mux}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// 1. GET /api/v1/admin/risk/incidents?status=detected&kind=fake_views
	listW := httptest.NewRecorder()
	mux.ServeHTTP(listW, httptest.NewRequest(http.MethodGet, "/api/v1/admin/risk/incidents?status=detected&kind=fake_views&page=1&pageSize=10", nil))
	if listW.Code != http.StatusOK {
		t.Fatalf("list incidents status=%d body=%s", listW.Code, listW.Body.String())
	}
	var listEnv struct {
		Data []IncidentDTO  `json:"data"`
		Meta transport.Meta `json:"meta"`
	}
	if err := json.Unmarshal(listW.Body.Bytes(), &listEnv); err != nil || len(listEnv.Data) != 1 || listEnv.Meta.Page.Total != 1 {
		t.Fatalf("unexpected incidents list: %+v err=%v", listEnv, err)
	}

	// 2. POST /api/v1/admin/risk/incidents/inc-rb-1/rollback (1st call executes hook, 2nd call replays idempotently!)
	rb1 := httptest.NewRecorder()
	mux.ServeHTTP(rb1, httptest.NewRequest(http.MethodPost, "/api/v1/admin/risk/incidents/inc-rb-1/rollback", bytes.NewBufferString(`{"reason":"confirmed bot views"}`)))
	if rb1.Code != http.StatusOK {
		t.Fatalf("rollback 1 status=%d body=%s", rb1.Code, rb1.Body.String())
	}
	var rbEnv1 struct {
		Data RollbackIncidentDTO `json:"data"`
	}
	if err := json.Unmarshal(rb1.Body.Bytes(), &rbEnv1); err != nil || !rbEnv1.Data.Applied || rbEnv1.Data.AlreadyRolledBack || hookCalls != 1 {
		t.Fatalf("unexpected rollback 1: %+v calls=%d", rbEnv1.Data, hookCalls)
	}

	rb2 := httptest.NewRecorder()
	mux.ServeHTTP(rb2, httptest.NewRequest(http.MethodPost, "/api/v1/admin/risk/incidents/inc-rb-1/rollback", nil))
	if rb2.Code != http.StatusOK {
		t.Fatalf("rollback 2 status=%d body=%s", rb2.Code, rb2.Body.String())
	}
	var rbEnv2 struct {
		Data RollbackIncidentDTO `json:"data"`
	}
	if err := json.Unmarshal(rb2.Body.Bytes(), &rbEnv2); err != nil || rbEnv2.Data.Applied || !rbEnv2.Data.AlreadyRolledBack || hookCalls != 1 {
		t.Fatalf("expected idempotent replay on rollback 2: %+v calls=%d", rbEnv2.Data, hookCalls)
	}

	// 3. POST /api/v1/admin/risk/incidents/inc-dis-2/dismiss
	disW := httptest.NewRecorder()
	mux.ServeHTTP(disW, httptest.NewRequest(http.MethodPost, "/api/v1/admin/risk/incidents/inc-dis-2/dismiss", bytes.NewBufferString(`{"reason":"false positive"}`)))
	if disW.Code != http.StatusOK {
		t.Fatalf("dismiss status=%d body=%s", disW.Code, disW.Body.String())
	}
	// Attempting rollback on dismissed incident returns 409 Conflict!
	rbDisW := httptest.NewRecorder()
	mux.ServeHTTP(rbDisW, httptest.NewRequest(http.MethodPost, "/api/v1/admin/risk/incidents/inc-dis-2/rollback", nil))
	if rbDisW.Code != http.StatusConflict {
		t.Fatalf("rollback dismissed status=%d, want 409", rbDisW.Code)
	}

	// 4. GET /api/v1/admin/risk/quarantined & DELETE /api/v1/admin/risk/quarantined/{actorKey}
	qListW := httptest.NewRecorder()
	mux.ServeHTTP(qListW, httptest.NewRequest(http.MethodGet, "/api/v1/admin/risk/quarantined?actorKind=account", nil))
	if qListW.Code != http.StatusOK {
		t.Fatalf("list quarantined status=%d body=%s", qListW.Code, qListW.Body.String())
	}
	var qEnv struct {
		Data []QuarantinedActorDTO `json:"data"`
	}
	if err := json.Unmarshal(qListW.Body.Bytes(), &qEnv); err != nil || len(qEnv.Data) != 1 || qEnv.Data[0].ActorKey != "account:bot-1" {
		t.Fatalf("unexpected quarantined list: %+v", qEnv.Data)
	}

	delPath := "/api/v1/admin/risk/quarantined/" + url.PathEscape("account:bot-1")
	delW := httptest.NewRecorder()
	mux.ServeHTTP(delW, httptest.NewRequest(http.MethodDelete, delPath, nil))
	if delW.Code != http.StatusNoContent {
		t.Fatalf("delete quarantined status=%d body=%s", delW.Code, delW.Body.String())
	}
	delAgainW := httptest.NewRecorder()
	mux.ServeHTTP(delAgainW, httptest.NewRequest(http.MethodDelete, delPath, nil))
	if delAgainW.Code != http.StatusNotFound {
		t.Fatalf("delete missing quarantined status=%d, want 404", delAgainW.Code)
	}

	// Verify static audit actions were emitted!
	actions := make([]string, 0, len(aud.events))
	for _, ev := range aud.events {
		actions = append(actions, ev.Action.String())
	}
	for _, want := range []string{"riskcontrol.incident.rollback", "riskcontrol.incident.dismiss", "riskcontrol.quarantine.release"} {
		if !slices.Contains(actions, want) {
			t.Fatalf("expected audit action %q in %v", want, actions)
		}
	}
}
