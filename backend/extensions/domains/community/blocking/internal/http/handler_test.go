package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Language", spec.Locale)
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message}})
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

type fakePatterns struct{}

func (fakePatterns) Classify(expr string) (bool, bool) {
	if expr == "[" {
		return false, false
	}
	if expr == "(a+)+" {
		return true, false
	}
	return true, true
}

type fakeBlockStore struct {
	rules []api.Rule
	err   error
}

func (f *fakeBlockStore) Create(_ context.Context, in api.CreateRuleInput) (api.Rule, error) {
	if f.err != nil {
		return api.Rule{}, f.err
	}
	r := api.Rule{RuleID: "01950000-0000-7000-8000-000000000001", Kind: in.Kind, Value: in.Value, TargetUID: in.TargetUID, TagID: in.TagID, CreatedAt: in.Now}
	f.rules = append(f.rules, r)
	return r, nil
}
func (f *fakeBlockStore) Delete(_ context.Context, _, ruleID string) error {
	if ruleID == "missing" {
		return api.ErrNotFound
	}
	return nil
}
func (f *fakeBlockStore) List(context.Context, api.ListQuery) ([]api.Rule, int64, error) {
	return f.rules, int64(len(f.rules)), nil
}

func TestBlockingModernThreeRoutesAndI18n(t *testing.T) {
	st := &fakeBlockStore{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     st,
		Patterns:  fakePatterns{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 3 {
		t.Fatalf("expected 3 cohesive blocking routes, got %d", len(routes))
	}

	// 1. Unicode keyword (30 CJK runes OK) -> 201 Created
	rec := httptest.NewRecorder()
	routes["POST /api/v1/me/blocks"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/blocks", strings.NewReader(`{"kind":"keyword","value":"剧透警告"}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"ruleId":"01950000-0000-7000-8000-000000000001"`) {
		t.Fatalf("unexpected keyword create: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Unsafe regex -> 422 localized zh-Hans
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/blocks", strings.NewReader(`{"kind":"regex","value":"(a+)+"}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/blocks"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"blocking.unsafe_regex"`) {
		t.Fatalf("unexpected unsafe regex: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. Self-block -> 422
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/blocks"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/blocks", strings.NewReader(`{"kind":"user","targetUid":10}`)))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"blocking.cannot_block_self"`) {
		t.Fatalf("expected self-block error: %d %s", rec.Code, rec.Body.String())
	}

	// 4. List rejects page=0
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/blocks"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/blocks?page=0", nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on page=0, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Delete rule -> 204 No Content (no body!)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/blocks/01950000-0000-7000-8000-000000000001", nil)
	req.SetPathValue("ruleId", "01950000-0000-7000-8000-000000000001")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/blocks/{ruleId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
}
