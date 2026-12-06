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
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, &g.p) }
}
func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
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

type fakeDanmakuStore struct{}

func (fakeDanmakuStore) Emit(_ context.Context, in api.EmitInput) (api.Item, error) {
	return api.Item{DanmakuID: "01950000-0000-7000-8000-000000000301", TimeSeconds: in.TimeSeconds, Text: in.Text, Color: in.Color, Mode: in.Mode, FontSize: in.FontSize}, nil
}
func (fakeDanmakuStore) List(context.Context, api.RangeQuery) ([]api.Item, error) {
	return []api.Item{{DanmakuID: "d-1", TimeSeconds: 12.5, Text: "2333", Color: "#FFFFFF", Mode: "scroll", FontSize: "medium"}}, nil
}
func (fakeDanmakuStore) Delete(context.Context, string, string, bool, int64) error { return nil }

func TestDanmakuBoundedRangeTextCapAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{Store: fakeDanmakuStore{}, Guard: fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Emit valid danmaku -> 201 Created
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/danmaku", strings.NewReader(`{"timeSeconds":12.5,"text":"太强了！","color":"#ffaa00","mode":"top","fontSize":"large"}`))
	req.SetPathValue("videoRef", "42")
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"color":"#FFAA00"`) {
		t.Fatalf("unexpected danmaku emit: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Oversized text (>200 runes) rejected localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/danmaku", strings.NewReader(`{"timeSeconds":1,"text":"`+strings.Repeat("弹", 201)+`"}`))
	req.SetPathValue("videoRef", "42")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans on >200 runes: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Invalid range fromSeconds > toSeconds rejected
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/danmaku?fromSeconds=50&toSeconds=10", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on inverted range, got %d", rec.Code)
	}
}
