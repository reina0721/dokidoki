package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/translation/internal/http"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type testRuntimeCfg struct {
	raw   []byte
	found bool
}

func (r *testRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return r.raw, 1, r.found, nil
}

type testTranslator struct {
	calls int
	err   error
}

func (tr *testTranslator) Translate(_ context.Context, req translate.Request) (translate.Result, error) {
	tr.calls++
	if tr.err != nil {
		return translate.Result{}, tr.err
	}
	detected := req.SourceLang
	if detected == "" {
		detected = "zh-Hans"
	}
	return translate.Result{
		TranslatedText:     "[" + req.TargetLang + "] " + req.Text,
		DetectedSourceLang: detected,
		Provider:           "sandbox",
	}, nil
}

type testAudit struct{ events []audit.Event }

func (a *testAudit) Record(_ context.Context, ev audit.Event) error {
	a.events = append(a.events, ev)
	return nil
}

type denyAdmission struct{}

func (denyAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denyAdmission) AllowOrigin(context.Context, admission.Class) bool { return true }

type testPeer struct{ ip netip.Addr }

func (p testPeer) ClientIP(*http.Request) (netip.Addr, bool) { return p.ip, p.ip.IsValid() }

type testGuard struct {
	principal *access.Principal
	allowPerm bool
}

func (g *testGuard) Optional(fn func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fn(w, r, g.principal)
	}
}

func (g *testGuard) RequirePermission(_ string, fn func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.allowPerm || g.principal == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fn(w, r, *g.principal)
	}
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json")
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", "60")
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{
			Code:    spec.Code,
			Message: spec.Message,
			Params:  spec.Params,
		},
	})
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

type routeMux struct {
	routes map[string]transport.Route
}

func (m *routeMux) AddRoute(r transport.Route) error {
	m.routes[r.ID] = r
	return nil
}

func (m *routeMux) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	routeKey := method + " " + strings.Split(path, "?")[0]
	rt, ok := m.routes[routeKey]
	if !ok {
		t.Fatalf("missing route %q", routeKey)
	}
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "198.51.100.42:54321"
	rec := httptest.NewRecorder()
	rt.Handle.ServeHTTP(rec, req)
	return rec
}

func TestListLanguagesPublic(t *testing.T) {
	mux := &routeMux{routes: map[string]transport.Route{}}
	cfg := &testRuntimeCfg{raw: []byte(`{"enabled":true,"maxTextLength":2500,"supportedLanguages":"en,ja,ko"}`), found: true}
	if err := (httpapi.Handlers{
		Store:      newMemStore(),
		Guard:      &testGuard{},
		Responder:  testResponder{},
		RuntimeCfg: cfg,
	}).Register(mux); err != nil {
		t.Fatal(err)
	}

	rec := mux.do(t, http.MethodGet, "/api/v1/translate/languages", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data httpapi.LanguagesResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Data.Enabled || env.Data.MaxTextLength != 2500 || !slices.Equal(env.Data.SupportedLanguages, []string{"en", "ja", "ko"}) {
		t.Fatalf("unexpected languages response: %+v", env.Data)
	}
}

func TestTranslateCacheHitMissAndNormalization(t *testing.T) {
	mux := &routeMux{routes: map[string]transport.Route{}}
	st := newMemStore()
	tr := &testTranslator{}
	clk := &testClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	guard := &testGuard{principal: &access.Principal{AccountID: "acc-1"}}
	if err := (httpapi.Handlers{
		Store:      st,
		Guard:      guard,
		Responder:  testResponder{},
		Translator: tr,
		Clock:      clk,
	}).Register(mux); err != nil {
		t.Fatal(err)
	}

	// First request -> cache miss, invokes provider.
	rec1 := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{
		"text":       "  Hello\r\nworld  ",
		"targetLang": "ja",
		"targetType": "comment",
		"targetId":   "cmt-123",
	})
	if rec1.Code != http.StatusOK {
		t.Fatalf("first translate status = %d, body = %s", rec1.Code, rec1.Body.String())
	}
	var res1 struct {
		Data httpapi.TranslateResponse `json:"data"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &res1); err != nil {
		t.Fatal(err)
	}
	if res1.Data.Cached || res1.Data.TargetLang != "ja" || res1.Data.Provider != "sandbox" || tr.calls != 1 {
		t.Fatalf("unexpected first response: %+v calls=%d", res1.Data, tr.calls)
	}

	// Second request with equivalent normalized text -> cache hit, provider NOT called again.
	rec2 := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{
		"text":       "Hello\nworld",
		"targetLang": "JA",
	})
	if rec2.Code != http.StatusOK {
		t.Fatalf("second translate status = %d, body = %s", rec2.Code, rec2.Body.String())
	}
	var res2 struct {
		Data httpapi.TranslateResponse `json:"data"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &res2); err != nil {
		t.Fatal(err)
	}
	if !res2.Data.Cached || res2.Data.TranslatedText != res1.Data.TranslatedText || tr.calls != 1 {
		t.Fatalf("expected cache hit without second provider call: %+v calls=%d", res2.Data, tr.calls)
	}
}

func TestTranslateValidationQuotaAndProviderUnavailable(t *testing.T) {
	mux := &routeMux{routes: map[string]transport.Route{}}
	st := newMemStore()
	tr := &testTranslator{}
	clk := &testClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	cfg := &testRuntimeCfg{raw: []byte(`{"enabled":true,"maxTextLength":100,"dailyGuestQuota":1,"supportedLanguages":"en,ja"}`), found: true}
	if err := (httpapi.Handlers{
		Store:         st,
		Guard:         &testGuard{},
		Responder:     testResponder{},
		Translator:    tr,
		RuntimeCfg:    cfg,
		Clock:         clk,
		PeerExtractor: testPeer{ip: netip.MustParseAddr("203.0.113.10")},
	}).Register(mux); err != nil {
		t.Fatal(err)
	}

	assertErrCode := func(rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
		t.Helper()
		if rec.Code != wantStatus {
			t.Fatalf("status = %d, want %d, body = %s", rec.Code, wantStatus, rec.Body.String())
		}
		var env transport.ErrorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		if env.Error.Code != wantCode {
			t.Fatalf("error code = %q, want %q", env.Error.Code, wantCode)
		}
	}

	// Empty text -> 422 translation.invalid_text
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "   ", "targetLang": "en"}), http.StatusUnprocessableEntity, "translation.invalid_text")

	// Too long -> 422 translation.text_too_long
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": strings.Repeat("a", 101), "targetLang": "en"}), http.StatusUnprocessableEntity, "translation.text_too_long")

	// Malformed language -> 422 translation.invalid_language
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hi", "targetLang": "not-a-lang-tag-123"}), http.StatusUnprocessableEntity, "translation.invalid_language")

	// Unsupported language -> 422 translation.unsupported_language
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hi", "targetLang": "fr"}), http.StatusUnprocessableEntity, "translation.unsupported_language")

	// Invalid targetType -> 422 translation.invalid_input
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hi", "targetLang": "en", "targetType": "bad type!"}), http.StatusUnprocessableEntity, "translation.invalid_input")

	// First guest translation succeeds (consumes dailyGuestQuota=1).
	okRec := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hello", "targetLang": "ja"})
	if okRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", okRec.Code, okRec.Body.String())
	}

	// Second guest translation exceeds daily quota -> 429 translation.quota_exceeded.
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "world", "targetLang": "ja"}), http.StatusTooManyRequests, "translation.quota_exceeded")

	// Disabled service -> 503 translation.disabled.
	cfg.raw = []byte(`{"enabled":false}`)
	assertErrCode(mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hello", "targetLang": "ja"}), http.StatusServiceUnavailable, "translation.disabled")

	// Nil translator or provider error -> 503 translation.provider_unavailable.
	muxNoProv := &routeMux{routes: map[string]transport.Route{}}
	if err := (httpapi.Handlers{
		Store:      newMemStore(),
		Guard:      &testGuard{principal: &access.Principal{AccountID: "acc-2"}},
		Responder:  testResponder{},
		Translator: nil,
	}).Register(muxNoProv); err != nil {
		t.Fatal(err)
	}
	assertErrCode(muxNoProv.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hello", "targetLang": "ja"}), http.StatusServiceUnavailable, "translation.provider_unavailable")

	tr.err = errors.New("upstream timeout")
	muxFailProv := &routeMux{routes: map[string]transport.Route{}}
	if err := (httpapi.Handlers{
		Store:      newMemStore(),
		Guard:      &testGuard{principal: &access.Principal{AccountID: "acc-2"}},
		Responder:  testResponder{},
		Translator: tr,
	}).Register(muxFailProv); err != nil {
		t.Fatal(err)
	}
	assertErrCode(muxFailProv.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hello", "targetLang": "ja"}), http.StatusServiceUnavailable, "translation.provider_unavailable")

	// Admission rejection -> 429 translation.rate_limited.
	muxDenied := &routeMux{routes: map[string]transport.Route{}}
	if err := (httpapi.Handlers{
		Store:     newMemStore(),
		Guard:     &testGuard{},
		Responder: testResponder{},
		Admission: denyAdmission{},
	}).Register(muxDenied); err != nil {
		t.Fatal(err)
	}
	assertErrCode(muxDenied.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "hello", "targetLang": "ja"}), http.StatusTooManyRequests, "translation.rate_limited")
}

func TestAdminCacheStatsAndPurgeAudit(t *testing.T) {
	mux := &routeMux{routes: map[string]transport.Route{}}
	st := newMemStore()
	tr := &testTranslator{}
	aud := &testAudit{}
	clk := &testClock{now: time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)}
	cfg := &testRuntimeCfg{raw: []byte(`{"cacheTTLSeconds":60}`), found: true}
	guard := &testGuard{principal: &access.Principal{AccountID: "admin-1"}, allowPerm: true}

	if err := (httpapi.Handlers{
		Store:      st,
		Guard:      guard,
		Responder:  testResponder{},
		Translator: tr,
		RuntimeCfg: cfg,
		Audit:      aud,
		Clock:      clk,
	}).Register(mux); err != nil {
		t.Fatal(err)
	}

	// Populate one entry and hit it once.
	if rec := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "one", "targetLang": "en"}); rec.Code != http.StatusOK {
		t.Fatalf("seed 1 failed: %d", rec.Code)
	}
	if rec := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "one", "targetLang": "en"}); rec.Code != http.StatusOK {
		t.Fatalf("seed 1 hit failed: %d", rec.Code)
	}

	// Advance clock by 120s so first entry expires, then seed a second active entry.
	clk.now = clk.now.Add(120 * time.Second)
	if rec := mux.do(t, http.MethodPost, "/api/v1/translate", map[string]any{"text": "two", "targetLang": "en"}); rec.Code != http.StatusOK {
		t.Fatalf("seed 2 failed: %d", rec.Code)
	}

	statsRec := mux.do(t, http.MethodGet, "/api/v1/admin/translate/cache/stats", nil)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("stats status = %d, body = %s", statsRec.Code, statsRec.Body.String())
	}
	var statsEnv struct {
		Data httpapi.CacheStatsResponse `json:"data"`
	}
	if err := json.Unmarshal(statsRec.Body.Bytes(), &statsEnv); err != nil {
		t.Fatal(err)
	}
	if statsEnv.Data.TotalEntries != 2 || statsEnv.Data.ActiveEntries != 1 || statsEnv.Data.ExpiredEntries != 1 || statsEnv.Data.TotalHits != 1 {
		t.Fatalf("unexpected stats: %+v", statsEnv.Data)
	}

	// Purge expired only (default scope).
	purgeExp := mux.do(t, http.MethodDelete, "/api/v1/admin/translate/cache", nil)
	if purgeExp.Code != http.StatusOK {
		t.Fatalf("purge expired status = %d, body = %s", purgeExp.Code, purgeExp.Body.String())
	}
	var purgeExpEnv struct {
		Data httpapi.PurgeCacheResponse `json:"data"`
	}
	if err := json.Unmarshal(purgeExp.Body.Bytes(), &purgeExpEnv); err != nil {
		t.Fatal(err)
	}
	if purgeExpEnv.Data.Scope != "expired" || purgeExpEnv.Data.DeletedCount != 1 {
		t.Fatalf("unexpected purge expired outcome: %+v", purgeExpEnv.Data)
	}

	// Purge all remaining entries.
	purgeAll := mux.do(t, http.MethodDelete, "/api/v1/admin/translate/cache?scope=all", nil)
	if purgeAll.Code != http.StatusOK {
		t.Fatalf("purge all status = %d, body = %s", purgeAll.Code, purgeAll.Body.String())
	}
	var purgeAllEnv struct {
		Data httpapi.PurgeCacheResponse `json:"data"`
	}
	if err := json.Unmarshal(purgeAll.Body.Bytes(), &purgeAllEnv); err != nil {
		t.Fatal(err)
	}
	if purgeAllEnv.Data.Scope != "all" || purgeAllEnv.Data.DeletedCount != 1 {
		t.Fatalf("unexpected purge all outcome: %+v", purgeAllEnv.Data)
	}

	// Invalid scope rejected with 422.
	badScope := mux.do(t, http.MethodDelete, "/api/v1/admin/translate/cache?scope=bogus", nil)
	if badScope.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad scope status = %d, want 422", badScope.Code)
	}

	// Verify audit trail recorded both purges with static action translation.cache.purge.
	if len(aud.events) != 2 {
		t.Fatalf("expected 2 audit events, got %d", len(aud.events))
	}
	for i, ev := range aud.events {
		if ev.Action.String() != "translation.cache.purge" || ev.Outcome != audit.Succeeded {
			t.Fatalf("audit event[%d] = %+v", i, ev)
		}
	}
}
