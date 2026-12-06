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
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}

type stubResponder struct{}

func (stubResponder) OK(w http.ResponseWriter, _ *http.Request, data any, _ ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data})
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

type fakeVoteStore struct{}

func (fakeVoteStore) Summary(context.Context, string, string) (int64, int64, string, error) {
	return 1, 0, "up", nil
}
func (fakeVoteStore) Vote(_ context.Context, ref, _ string, _ int64, dir string, _ int64) (api.SummaryResult, error) {
	if ref == "missing" {
		return api.SummaryResult{}, api.ErrVideoNotFound
	}
	return api.SummaryResult{VideoUUID: "v-1", VideoID: 42, Upvotes: 1, Downvotes: 0, ViewerVote: dir}, nil
}
func (fakeVoteStore) RemoveVote(context.Context, string, string) error { return nil }

func TestVotesIdempotentPutDeleteAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{Store: fakeVoteStore{}, Guard: fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPut, "/api/v1/videos/42/vote", strings.NewReader(`{"direction":"up"}`))
	req.SetPathValue("videoRef", "42")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/videos/{videoRef}/vote"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"viewerVote":"up"`) {
		t.Fatalf("unexpected vote: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/videos/42/vote", strings.NewReader(`{"direction":"sideways"}`))
	req.SetPathValue("videoRef", "42")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/videos/{videoRef}/vote"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/videos/42/vote", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/videos/{videoRef}/vote"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204: %d", rec.Code)
	}
}
