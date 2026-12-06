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
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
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

type fakeRepo struct {
	folders []api.Folder
	err     error
}

func (f *fakeRepo) Create(_ context.Context, in api.CreateFolderInput) (api.Folder, error) {
	if f.err != nil {
		return api.Folder{}, f.err
	}
	row := api.Folder{FavoriteID: int64(len(f.folders) + 1), OwnerAccountID: in.OwnerAccountID, OwnerUID: in.OwnerUID, Title: in.Title, Description: in.Description, Visibility: in.Visibility, CreatedAt: in.Now, UpdatedAt: in.Now}
	f.folders = append(f.folders, row)
	return row, nil
}
func (f *fakeRepo) ListByOwner(context.Context, api.ListQuery) ([]api.Folder, int64, error) {
	return f.folders, int64(len(f.folders)), f.err
}
func (f *fakeRepo) ListPublicByUID(context.Context, api.PublicListQuery) ([]api.Folder, int64, error) {
	return f.folders, int64(len(f.folders)), f.err
}
func (f *fakeRepo) AddVideo(_ context.Context, _ string, favoriteID int64, videoRef string, now int64) (api.FavoriteVideo, error) {
	return api.FavoriteVideo{FavoriteID: favoriteID, VideoUUID: videoRef, VideoID: 42, Title: "Demo", AddedAt: now}, nil
}
func (f *fakeRepo) RemoveVideo(context.Context, string, int64, string, int64) error { return nil }
func (f *fakeRepo) ListVideos(_ context.Context, _ string, favoriteID int64, _, _ int) ([]api.FavoriteVideo, int64, error) {
	return []api.FavoriteVideo{{FavoriteID: favoriteID, VideoUUID: "v-1", VideoID: 42, Title: "Demo"}}, 1, nil
}
func (f *fakeRepo) Update(_ context.Context, in api.UpdateFolderInput) (api.Folder, error) {
	if in.FavoriteID == 99 {
		return api.Folder{}, api.ErrForbidden
	}
	if len(f.folders) == 0 {
		return api.Folder{}, api.ErrNotFound
	}
	row := f.folders[0]
	if in.Title != nil {
		row.Title = *in.Title
	}
	if in.Visibility != nil {
		row.Visibility = *in.Visibility
	}
	f.folders[0] = row
	return row, nil
}
func (f *fakeRepo) Delete(_ context.Context, _ string, id int64) error {
	if id == 404 {
		return api.ErrNotFound
	}
	return nil
}

func TestFavoritesModernRESTAndI18n(t *testing.T) {
	repo := &fakeRepo{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     repo,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 8 {
		t.Fatalf("expected 8 favorites routes, got %d", len(routes))
	}

	// 1. Create folder -> 201 Created with strong enum visibility
	rec := httptest.NewRecorder()
	routes["POST /api/v1/me/favorites"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites", strings.NewReader(`{"title":"Watch Later","visibility":"private"}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"favoriteId":1`) || !strings.Contains(rec.Body.String(), `"visibility":"private"`) {
		t.Fatalf("unexpected create response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Invalid visibility -> 422 localized zh-Hans
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites", strings.NewReader(`{"title":"Bad","visibility":"0"}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/favorites"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"favorites.invalid_visibility"`) {
		t.Fatalf("unexpected invalid visibility: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. List -> 200 with page meta
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/favorites"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/favorites?page=1&pageSize=10&sort=createdAt&order=desc", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("unexpected list: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Patch forbidden -> 403
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/favorites/99", strings.NewReader(`{"title":"Hack"}`))
	req.SetPathValue("favoriteId", "99")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/favorites/{favoriteId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Delete -> 204 No Content
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/favorites/1", nil)
	req.SetPathValue("favoriteId", "1")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/favorites/{favoriteId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
}
