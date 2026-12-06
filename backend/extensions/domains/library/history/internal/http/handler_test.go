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
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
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

type fakeHistory struct {
	lastUpsert api.UpsertInput
	entries    []api.Entry
}

func (f *fakeHistory) Upsert(_ context.Context, in api.UpsertInput) (api.Entry, error) {
	f.lastUpsert = in
	anchor := ""
	if in.Anchor != nil {
		anchor = *in.Anchor
	}
	e := api.Entry{AccountID: in.AccountID, UID: in.UID, TargetType: in.TargetType, TargetID: in.TargetID, Anchor: anchor, UpdatedAt: in.Now}
	f.entries = []api.Entry{e}
	return e, nil
}
func (f *fakeHistory) DeleteEntry(context.Context, string, string, string) error { return nil }
func (f *fakeHistory) ClearAll(context.Context, string) error                    { return nil }
func (f *fakeHistory) List(_ context.Context, _ api.ListQuery) ([]api.Entry, int64, error) {
	return f.entries, int64(len(f.entries)), nil
}

func TestHistoryModernUpsertAnchorPreservationAndI18n(t *testing.T) {
	st := &fakeHistory{}
	routes := fakeRoutes{}
	h := Handlers{
		Writer:    st,
		Reader:    st,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 7 {
		t.Fatalf("expected 7 history routes, got %d", len(routes))
	}

	// 1. Omitted anchor leaves UpsertInput.Anchor == nil (never clobbers existing anchor!)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/history/video/12345", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "video")
	req.SetPathValue("targetId", "12345")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastUpsert.Anchor != nil {
		t.Fatalf("omitted anchor must stay nil: code=%d anchor=%v body=%s", rec.Code, st.lastUpsert.Anchor, rec.Body.String())
	}

	// 2. Explicit anchor sets value
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/history/video/12345", strings.NewReader(`{"anchor":"125.5"}`))
	req.SetPathValue("targetType", "video")
	req.SetPathValue("targetId", "12345")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastUpsert.Anchor == nil || *st.lastUpsert.Anchor != "125.5" {
		t.Fatalf("expected anchor 125.5, got %v", st.lastUpsert.Anchor)
	}

	// 3. Invalid targetType returns localized zh-Hans error
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/history/invalid/1", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "invalid")
	req.SetPathValue("targetId", "1")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"history.invalid_target"`) {
		t.Fatalf("unexpected invalid target response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 4. List paginated
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/history"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/history?targetType=video&query=abc&page=1&pageSize=10", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("unexpected list response: %d %s", rec.Code, rec.Body.String())
	}
}
