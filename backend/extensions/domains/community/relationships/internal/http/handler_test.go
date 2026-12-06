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
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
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
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

type fakeRelStore struct {
	privateFollowers bool
}

func (f *fakeRelStore) Follow(context.Context, string, int64, int64) error { return nil }
func (f *fakeRelStore) Unfollow(context.Context, string, int64) error      { return nil }
func (f *fakeRelStore) Stats(_ context.Context, uid int64, _ string) (api.Stats, error) {
	return api.Stats{UID: uid, FollowingCount: 5, FollowersCount: 12, IsFollowing: true}, nil
}
func (f *fakeRelStore) ListFollowing(context.Context, api.PageQuery) ([]api.RelationUser, int64, error) {
	return []api.RelationUser{{UID: 20, Username: "bob"}}, 1, nil
}
func (f *fakeRelStore) ListFollowers(context.Context, api.PageQuery) ([]api.RelationUser, int64, error) {
	if f.privateFollowers {
		return nil, 0, api.ErrPrivacyRestricted
	}
	return []api.RelationUser{{UID: 30, Username: "carol"}}, 1, nil
}

func TestRelationshipsModernIdempotentRoutesAndI18n(t *testing.T) {
	st := &fakeRelStore{privateFollowers: true}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     st,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 5 {
		t.Fatalf("expected 5 relationships routes, got %d", len(routes))
	}

	// 1. Idempotent follow -> 200
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/following/20", nil)
	req.SetPathValue("uid", "20")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"following":true`) {
		t.Fatalf("unexpected follow: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Self-follow -> 422 localized zh-Hans
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/following/10", nil)
	req.SetPathValue("uid", "10")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"relationships.cannot_follow_self"`) {
		t.Fatalf("unexpected self-follow: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. Idempotent unfollow -> 204
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/following/20", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/following/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	// 4. Privacy restricted followers -> 403
	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/20/followers", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/followers"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"relationships.privacy_restricted"`) {
		t.Fatalf("expected 403 privacy restricted, got %d %s", rec.Code, rec.Body.String())
	}
}
