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
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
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

type fakeTagRepo struct{}

func (fakeTagRepo) Create(_ context.Context, in api.CreateInput) (api.Tag, error) {
	return api.Tag{TagID: 1, DefaultLocale: in.DefaultLocale, Names: in.Names, DisplayName: in.Names[0].PrimaryName, DisplayLocale: in.Names[0].Locale}, nil
}
func (fakeTagRepo) Update(_ context.Context, in api.UpdateInput) (api.Tag, error) {
	return api.Tag{TagID: in.TagID, DefaultLocale: "en", Names: in.Names, DisplayName: "Anime", DisplayLocale: "en"}, nil
}
func (fakeTagRepo) Delete(context.Context, int64) error { return nil }
func (fakeTagRepo) Search(_ context.Context, q api.SearchQuery) ([]api.Tag, int64, error) {
	name, loc := "Anime", "en"
	if len(q.AcceptedLocales) > 0 && q.AcceptedLocales[0] == "zh-Hans" {
		name, loc = "动画", "zh-Hans"
	}
	return []api.Tag{{TagID: 1, DefaultLocale: "en", DisplayName: name, DisplayLocale: loc}}, 1, nil
}
func (fakeTagRepo) GetByID(_ context.Context, id int64, _ []string) (api.Tag, error) {
	if id == 404 {
		return api.Tag{}, api.ErrNotFound
	}
	return api.Tag{TagID: id, DefaultLocale: "en", DisplayName: "Anime", DisplayLocale: "en"}, nil
}

func TestTagsMultilingualUGCAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Store:     fakeTagRepo{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	// 1. Create multilingual UGC tag -> 201 Created
	rec := httptest.NewRecorder()
	routes["POST /api/v1/tags"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"defaultLocale":"en","names":[{"locale":"en","primaryName":"Anime","aliases":["Animation"]},{"locale":"zh-Hans","primaryName":"动画"}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"tagId":1`) {
		t.Fatalf("unexpected tag create: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Search negotiates Accept-Language -> zh-Hans displayName
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tags?query=ani", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/tags"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"displayName":"动画"`) {
		t.Fatalf("unexpected localized tag search: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Invalid locale -> 422 localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tags", strings.NewReader(`{"defaultLocale":"bad_locale","names":[{"locale":"bad_locale","primaryName":"X"}]}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/tags"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"tags.invalid_locale"`) {
		t.Fatalf("unexpected invalid locale: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}
}
