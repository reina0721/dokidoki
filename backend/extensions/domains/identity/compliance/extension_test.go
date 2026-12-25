package compliance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/compliance/internal/locales"
	"github.com/reina0721/dokidoki/backend/tests/support/datastoretest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
	"go.yaml.in/yaml/v3"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

type testGuard struct{ principal access.Principal }

func (g testGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		next(w, r, g.principal)
	}
}
func (g testGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g testGuard) RequireBearerOnly(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}

type testResponder struct{}

func (testResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer never fails on memory recorder.
}

func (testResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m}) // Test response writer never fails on memory recorder.
}

func (testResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (testResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if spec.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(spec.RetryAfter))
	}
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{ // Test response writer never fails on memory recorder.
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Params: spec.Params, Details: spec.Details},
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

type routeMux struct{ mux *http.ServeMux }

func (m *routeMux) AddRoute(rt transport.Route) error {
	m.mux.Handle(rt.Method+" "+rt.Path, rt.Handle)
	return nil
}

type schemaSink struct{ items []datastore.SchemaSpec }

func (s *schemaSink) AddSchema(spec datastore.SchemaSpec) error {
	s.items = append(s.items, spec)
	return nil
}

type evaluatorSink struct{ eval access.ComplianceEvaluator }

func (s *evaluatorSink) AddComplianceEvaluator(e access.ComplianceEvaluator) error {
	s.eval = e
	return nil
}

type exportSink struct{ sources []content.ExportSource }

func (s *exportSink) AddExportSource(src content.ExportSource) error {
	s.sources = append(s.sources, src)
	return nil
}

type cleanupSink struct{ hooks []content.CleanupHook }

func (s *cleanupSink) AddCleanupHook(h content.CleanupHook) error {
	s.hooks = append(s.hooks, h)
	return nil
}

type stubRealname struct{}

func (stubRealname) Verify(_ context.Context, req realname.Request) (realname.Result, error) {
	if req.DocumentNumber == "BAD" {
		return realname.Result{}, realname.ErrInvalidDocument
	}
	return realname.Result{
		Verified:       true,
		Adult:          true,
		BirthYearMonth: "1994-08",
		ProviderRef:    "sandbox:ok",
		MaskedName:     "A***",
		MaskedDocument: "110***********1234",
	}, nil
}

func TestComplianceExtensionEndToEndMongo(t *testing.T) {
	ctx := t.Context()

	var schemas schemaSink
	if err := compliance.RegisterSetups(compliance.SetupInputs{Schemas: &schemas}); err != nil {
		t.Fatalf("RegisterSetups: %v", err)
	}
	ds := datastoretest.NewStore(t, "domains.compliance", schemas.items...)

	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	clk := &testClock{now: time.Date(2026, 6, 15, 23, 0, 0, 0, shanghai)}

	var evalSink evaluatorSink
	storeOut, err := compliance.BindStore(compliance.StoreInputs{
		Store:      ds,
		Clock:      clk,
		Evaluators: &evalSink,
	})
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}
	if evalSink.eval == nil {
		t.Fatal("expected BindStore to contribute ComplianceEvaluator")
	}

	settings, err := compliance.LoadSettings(ctx, configport.Values{"COMPLIANCE_HASH_PEPPER": "e2e-pepper"})
	if err != nil || settings.HashPepper != "e2e-pepper" {
		t.Fatalf("LoadSettings: %+v err=%v", settings, err)
	}

	principal := access.Principal{AccountID: "0194a1b2-0000-7000-8000-000000000101", UID: 101}
	routes := &routeMux{mux: http.NewServeMux()}
	if err := compliance.BindHTTP(compliance.HTTPInputs{
		Settings:  settings,
		Store:     storeOut.Store,
		Realname:  stubRealname{},
		Decisions: testGuard{principal: principal},
		Responder: testResponder{},
		Clock:     clk,
		Routes:    routes,
	}); err != nil {
		t.Fatalf("BindHTTP: %v", err)
	}

	var exports exportSink
	if err := compliance.RegisterExport(compliance.ExportInputs{Store: storeOut.Store, Sources: &exports}); err != nil {
		t.Fatalf("RegisterExport: %v", err)
	}
	var cleanups cleanupSink
	if err := compliance.RegisterCleanup(compliance.CleanupInputs{Store: storeOut.Store, Hooks: &cleanups}); err != nil {
		t.Fatalf("RegisterCleanup: %v", err)
	}

	send := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		routes.mux.ServeHTTP(rec, req)
		return rec
	}

	// 1. Before real-name verification: adult content denied
	dec, err := evalSink.eval(ctx, &principal, access.RatingAdult, false)
	if err != nil || dec.Allowed || dec.Code != "age_restricted" {
		t.Fatalf("before verification expected age_restricted, got %+v err=%v", dec, err)
	}

	// 2. Submit real-name verification
	res := send(http.MethodPost, "/api/v1/me/realname-verification", `{"fullName":"Alice Chen","documentType":"national_id","documentNumber":"110105199408121234"}`)
	if res.Code != http.StatusCreated || res.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("POST realname-verification: %d %s", res.Code, res.Body.String())
	}

	// Adult content now allowed
	dec, err = evalSink.eval(ctx, &principal, access.RatingAdult, false)
	if err != nil || !dec.Allowed {
		t.Fatalf("after verification expected allowed, got %+v err=%v", dec, err)
	}

	// 3. GET realname-verification returns masked status
	res = send(http.MethodGet, "/api/v1/me/realname-verification", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"verified":true`) {
		t.Fatalf("GET realname-verification: %d %s", res.Code, res.Body.String())
	}

	// 4. Enable Youth Mode -> at 23:00 CST curfew triggers youth_curfew
	res = send(http.MethodPut, "/api/v1/me/youth-mode", `{"enabled":true,"pin":"2468","dailyLimitMinutes":40,"timezone":"Asia/Shanghai"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("PUT youth-mode enable: %d %s", res.Code, res.Body.String())
	}
	dec, err = evalSink.eval(ctx, &principal, access.RatingAll, true)
	if err != nil || dec.Allowed || dec.Code != "youth_curfew" {
		t.Fatalf("expected youth_curfew at 23:00 CST, got %+v err=%v", dec, err)
	}

	// 5. Heartbeat & guardian extend unlock session
	res = send(http.MethodPost, "/api/v1/me/youth-mode/heartbeat", `{"deltaSeconds":120}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"usedSecondsToday":120`) {
		t.Fatalf("POST heartbeat: %d %s", res.Code, res.Body.String())
	}
	res = send(http.MethodPost, "/api/v1/me/youth-mode/extend", `{"pin":"2468","extendMinutes":45}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"locked":false`) {
		t.Fatalf("POST extend: %d %s", res.Code, res.Body.String())
	}
	dec, err = evalSink.eval(ctx, &principal, access.RatingAll, true)
	if err != nil || !dec.Allowed {
		t.Fatalf("after extend expected allowed, got %+v err=%v", dec, err)
	}

	// 6. Export source returns clean JSON without pinHash/documentHash
	rawExport, err := exports.sources[0].Export(ctx, principal.AccountID)
	if err != nil || strings.Contains(string(rawExport), "argon2id") || !strings.Contains(string(rawExport), "1994-08") {
		t.Fatalf("compliance export source: err=%v body=%s", err, string(rawExport))
	}

	// 7. Cleanup hook deletes verification & youth mode records
	if err := cleanups.hooks[0].AnonymizeAccount(ctx, principal.AccountID); err != nil {
		t.Fatalf("cleanup hook: %v", err)
	}
	active, err := storeOut.Status.IsYouthModeActive(ctx, principal.AccountID)
	if err != nil || active {
		t.Fatalf("expected youth mode inactive after cleanup, got %v err=%v", active, err)
	}
}

func TestComplianceManifestOpenAPIAndLocalesParity(t *testing.T) {
	keys, err := locales.Catalog().Validate()
	if err != nil || len(keys) == 0 {
		t.Fatalf("locales.Catalog().Validate(): keys=%v err=%v", keys, err)
	}
	var manifest spi.Manifest
	if err := manifestfile.Read("extension.json", &manifest); err != nil {
		t.Fatalf("parse extension.json: %v", err)
	}
	declared := map[string]bool{}
	for _, u := range manifest.Units {
		for _, c := range u.Contributes {
			if c.Slot == "transport.http.routes" {
				for _, id := range c.IDs {
					declared[id] = true
				}
			}
		}
	}
	rawOpenAPI, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(rawOpenAPI, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	documented := map[string]bool{}
	for p, methods := range doc.Paths {
		for m := range methods {
			documented[strings.ToUpper(m)+" "+p] = true
		}
	}
	if len(declared) != len(documented) {
		t.Fatalf("route count mismatch: declared=%v documented=%v", declared, documented)
	}
	for id := range declared {
		if !documented[id] {
			t.Errorf("declared route %q missing from openapi.yaml", id)
		}
	}
}
