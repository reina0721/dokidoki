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
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ principal access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, &g.principal) }
}
func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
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

type fakeStore struct {
	lastSettings map[string]any
	publicErr    error
}

func (f *fakeStore) GetMe(context.Context, string) (api.Profile, api.Settings, error) {
	return api.Profile{AccountID: "acct-1", UID: 10, Username: "alice"}, api.Settings{Locale: "en", Timezone: "UTC", UnitSystem: "metric", ReducedMotion: true}, nil
}
func (f *fakeStore) UpdateProfile(_ context.Context, id string, uid int64, p api.ProfilePatch) (api.Profile, error) {
	name := ""
	if p.Nickname != nil {
		name = *p.Nickname
	}
	return api.Profile{AccountID: id, UID: uid, Nickname: name}, nil
}
func (f *fakeStore) GetSettings(context.Context, string) (api.Settings, error) {
	return api.Settings{Locale: "en", Timezone: "UTC", UnitSystem: "metric"}, nil
}
func (f *fakeStore) UpdateSettings(_ context.Context, _ string, _ int64, fields map[string]any, _ int64) (api.Settings, error) {
	f.lastSettings = fields
	rm, _ := fields["reducedMotion"].(bool)
	loc, _ := fields["locale"].(string)
	return api.Settings{Locale: loc, Timezone: "UTC", UnitSystem: "metric", ReducedMotion: rm}, nil
}
func (f *fakeStore) GetPublicProfile(context.Context, int64, string) (api.Profile, error) {
	if f.publicErr != nil {
		return api.Profile{}, f.publicErr
	}
	return api.Profile{AccountID: "acct-2", UID: 20, Username: "bob"}, nil
}
func (f *fakeStore) AdminListUsers(context.Context, api.AdminUsersQuery) ([]api.Profile, int64, error) {
	return []api.Profile{}, 0, nil
}
func (f *fakeStore) AdminApproveProfile(context.Context, int64, string, int64) error { return nil }
func (f *fakeStore) AdminClearProfile(context.Context, int64, string, int64) error   { return nil }

type fakeNames struct{}

func (fakeNames) NameAvailable(context.Context, string, string) (bool, error) { return true, nil }

func TestProfilesModernSettingsReducedMotionAndI18n(t *testing.T) {
	st := &fakeStore{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     st,
		Names:     fakeNames{},
		Guard:     fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 11 {
		t.Fatalf("expected 11 modern profiles routes, got %d", len(routes))
	}

	// 1. PATCH /api/v1/me/settings with locale, timezone, unitSystem, reducedMotion (Decision D4!), and privacy (no privary typo!)
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/me/settings", strings.NewReader(`{"locale":"zh-Hans","timezone":"UTC","unitSystem":"metric","reducedMotion":true,"privacy":{"following":"followers","favorites":"private"}}`))
	rec := httptest.NewRecorder()
	routes["PATCH /api/v1/me/settings"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastSettings["reducedMotion"] != true || st.lastSettings["locale"] != "zh-Hans" {
		t.Fatalf("unexpected settings patch: code=%d fields=%+v body=%s", rec.Code, st.lastSettings, rec.Body.String())
	}

	// 2. Invalid locale rejected with localized zh-Hans error
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/settings", strings.NewReader(`{"locale":"not_a_locale"}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/settings"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"profiles.invalid_locale"`) {
		t.Fatalf("unexpected invalid locale: code=%d lang=%q body=%s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. Unknown field "privary" rejected cleanly by strict decoder
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/settings", strings.NewReader(`{"userPrivaryVisibilitiesSetting":[]}`))
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/settings"].ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on legacy typo field, got %d", rec.Code)
	}

	// 4. GET /api/v1/me returns aggregate profile + reducedMotion settings
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reducedMotion":true`) {
		t.Fatalf("unexpected /me: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
