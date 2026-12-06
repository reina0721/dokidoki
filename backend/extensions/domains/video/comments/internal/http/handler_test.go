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
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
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

type fakeCommentStore struct{ nextFloor int64 }

func (f *fakeCommentStore) Create(_ context.Context, in api.CreateInput) (api.Comment, error) {
	f.nextFloor++
	return api.Comment{CommentID: "01950000-0000-7000-8000-000000000201", VideoUUID: "v-1", VideoID: 42, Floor: f.nextFloor, AuthorUID: in.AuthorUID, Text: in.Text}, nil
}
func (f *fakeCommentStore) List(context.Context, api.ListQuery) ([]api.Comment, int64, error) {
	return []api.Comment{{CommentID: "c-1", Floor: 1, Text: "First!"}}, 1, nil
}
func (f *fakeCommentStore) Delete(context.Context, string, string, bool, int64) error { return nil }
func (f *fakeCommentStore) Vote(_ context.Context, id, _, dir string, _ int64) (api.VoteSummary, error) {
	return api.VoteSummary{CommentID: id, Upvotes: 1, ViewerVote: dir}, nil
}
func (f *fakeCommentStore) RemoveVote(context.Context, string, string) error { return nil }

func TestCommentsImmutableFloorAndModernREST(t *testing.T) {
	st := &fakeCommentStore{}
	routes := fakeRoutes{}
	h := Handlers{Store: st, Guard: fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 6 {
		t.Fatalf("expected 6 comments routes, got %d", len(routes))
	}

	// 1. Emit comment allocates monotonic floor 1 -> 201 Created
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"Awesome video!"}`))
	req.SetPathValue("videoRef", "42")
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"floor":1`) {
		t.Fatalf("unexpected comment create: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Delete comment -> 204 No Content, next comment gets immutable floor 2!
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/comments/01950000-0000-7000-8000-000000000201", nil)
	req.SetPathValue("commentId", "01950000-0000-7000-8000-000000000201")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/comments/{commentId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"Second!"}`))
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"floor":2`) {
		t.Fatalf("expected immutable floor 2, got %d %s", rec.Code, rec.Body.String())
	}

	// 3. Empty comment rejected localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/comments", strings.NewReader(`{"text":"   "}`))
	req.SetPathValue("videoRef", "42")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/comments"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans, got %d %s", rec.Code, rec.Body.String())
	}
}
