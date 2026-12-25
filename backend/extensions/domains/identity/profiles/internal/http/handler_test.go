package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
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

type fakeStore struct {
	lastSettings  map[string]any
	publicErr     error
	publicProfile *api.Profile
	pinnedErr     error
	links         []api.ExternalLink
	lastLinkStat  string
	invisible     bool
	visitRecorded bool
}

func (f *fakeStore) GetMe(context.Context, string) (api.Profile, api.Settings, error) {
	return api.Profile{AccountID: "acct-1", UID: 10, Username: "alice"}, api.Settings{Locale: "en", Timezone: "UTC", UnitSystem: "metric", ReducedMotion: true}, nil
}
func (f *fakeStore) UpdateProfile(_ context.Context, id string, uid int64, p api.ProfilePatch) (api.Profile, error) {
	name := ""
	if p.Nickname != nil {
		name = *p.Nickname
	}
	return api.Profile{AccountID: id, UID: uid, Nickname: name, BannerCrop: p.BannerCrop}, nil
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
	if f.publicProfile != nil {
		return *f.publicProfile, nil
	}
	return api.Profile{AccountID: "acct-2", UID: 20, Username: "bob"}, nil
}
func (f *fakeStore) AdminListUsers(context.Context, api.AdminUsersQuery) ([]api.Profile, int64, error) {
	return []api.Profile{}, 0, nil
}
func (f *fakeStore) AdminApproveProfile(context.Context, int64, string, int64) error { return nil }
func (f *fakeStore) AdminRejectProfile(context.Context, int64, string, int64) error  { return nil }
func (f *fakeStore) AdminClearProfile(context.Context, int64, string, int64) error   { return nil }
func (f *fakeStore) GetOnboardingRecommendations(context.Context, string) (api.OnboardingRecommendations, error) {
	return api.OnboardingRecommendations{
		Creators: []api.RecommendedCreator{{AccountID: "acct-2", UID: 20, Username: "bob"}},
	}, nil
}
func (f *fakeStore) CompleteOnboarding(_ context.Context, _ string, _ int64, tags []int64, follows []int64, now int64) (api.OnboardingResult, error) {
	return api.OnboardingResult{InterestTagIDs: tags, OnboardingCompleted: true, OnboardingCompletedAt: now, FollowedCount: len(follows)}, nil
}
func (f *fakeStore) SetPinnedWorks(_ context.Context, _ string, _ int64, works []api.FeaturedWorkRef, now int64) ([]api.FeaturedWorkCard, error) {
	if f.pinnedErr != nil {
		return nil, f.pinnedErr
	}
	out := make([]api.FeaturedWorkCard, 0, len(works))
	for _, w := range works {
		out = append(out, api.FeaturedWorkCard{Kind: w.Kind, TargetID: w.TargetID, PinnedAt: now})
	}
	return out, nil
}
func (f *fakeStore) GetExternalLinks(context.Context, string) ([]api.ExternalLink, error) {
	return f.links, nil
}
func (f *fakeStore) PutExternalLinks(_ context.Context, _ string, _ int64, links []api.ExternalLinkInput, _ int64) ([]api.ExternalLink, error) {
	out := make([]api.ExternalLink, 0, len(links))
	for _, l := range links {
		out = append(out, api.ExternalLink{LinkID: "lnk-1", Label: l.Label, URL: l.URL, VerifyMethod: l.VerifyMethod, VerifyToken: "tok123", Status: "unverified"})
	}
	f.links = out
	return out, nil
}
func (f *fakeStore) MarkExternalLinkPending(_ context.Context, _, linkID, method string, _ int64) (api.ExternalLink, error) {
	for _, l := range f.links {
		if l.LinkID == linkID {
			l.Status = "pending"
			if method != "" {
				l.VerifyMethod = method
			}
			return l, nil
		}
	}
	return api.ExternalLink{}, api.ErrExternalLinkNotFound
}
func (f *fakeStore) UpdateExternalLinkVerification(_ context.Context, _, linkID, method, status string, checkedAt int64) (api.ExternalLink, error) {
	f.lastLinkStat = status
	return api.ExternalLink{LinkID: linkID, Label: "Blog", URL: "https://alice.example", VerifyMethod: method, Status: status, LastCheckedAt: checkedAt}, nil
}
func (f *fakeStore) SetOnlineStatus(_ context.Context, _ string, _ int64, s api.OnlineStatus, _ int64) (api.OnlineStatus, error) {
	return s, nil
}
func (f *fakeStore) ClearOnlineStatus(context.Context, string, int64, int64) error { return nil }
func (f *fakeStore) SetMood(_ context.Context, _ string, _ int64, m api.Mood, _ int64) (api.Mood, error) {
	return m, nil
}
func (f *fakeStore) ClearMood(context.Context, string, int64, int64) error { return nil }
func (f *fakeStore) RecordVisit(context.Context, int64, string, int64, int64) error {
	f.visitRecorded = true
	return nil
}
func (f *fakeStore) ListMyVisitors(context.Context, string, int, int) ([]api.Visitor, int64, bool, error) {
	if f.invisible {
		return []api.Visitor{}, 0, true, nil
	}
	return []api.Visitor{{AccountID: "acct-2", UID: 20, Username: "bob"}}, 1, false, nil
}
func (f *fakeStore) DeleteMyVisitor(context.Context, string, int64) error          { return nil }
func (f *fakeStore) ClearMyVisitors(context.Context, string) error                 { return nil }
func (f *fakeStore) TouchActiveRegion(context.Context, string, string, string, int64) error {
	return nil
}

type fakeNames struct{}

func (fakeNames) NameAvailable(context.Context, string, string) (bool, error) { return true, nil }

type fakeBannerSigner struct{}

func (fakeBannerSigner) SignDirectUpload(_ context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error) {
	return DirectUploadGrant{
		AssetKey:  "profile-banner-" + owner,
		UploadURL: "https://uploads.example/banner",
		Method:    http.MethodPut,
		ExpiresAt: time.Now().Add(10 * time.Minute).UnixMilli(),
	}, nil
}

type fakeEnqueuer struct{ lastReq jobs.Request }

func (f *fakeEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	f.lastReq = req
	return "job-123", nil
}
func (f *fakeEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (f *fakeEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type fakeSafeHTTP struct{ body string }

func (f fakeSafeHTTP) Fetch(_ context.Context, rawURL string, _ map[string]string, _ int64) (int, string, []byte, error) {
	return http.StatusOK, rawURL, []byte(f.body), nil
}

func TestProfilesModernSettingsReducedMotionAndI18n(t *testing.T) {
	st := &fakeStore{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:         st,
		Names:         fakeNames{},
		Guard:         fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
		PurposeUpload: fakeBannerSigner{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 28 {
		t.Fatalf("expected 28 modern profiles routes, got %d", len(routes))
	}

	// 1. PATCH /api/v1/me/settings emits dotted privacy keys so partial patches never clobber!
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/me/settings", strings.NewReader(`{"locale":"zh-Hans","timezone":"UTC","unitSystem":"metric","reducedMotion":true,"privacy":{"following":"followers","favorites":"private","timelineRange":"6m","disallowAICrawling":true}}`))
	rec := httptest.NewRecorder()
	routes["PATCH /api/v1/me/settings"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastSettings["reducedMotion"] != true || st.lastSettings["locale"] != "zh-Hans" ||
		st.lastSettings["privacy.following"] != "followers" || st.lastSettings["privacy.timelineRange"] != "6m" || st.lastSettings["privacy.disallowAICrawling"] != true {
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

func TestProfilesWave2Routes(t *testing.T) {
	st := &fakeStore{
		publicProfile: &api.Profile{
			AccountID:              "acct-2",
			UID:                    20,
			Username:               "bob",
			DisallowSearchIndexing: true,
			DisallowAICrawling:     true,
			Badge:                  &api.BadgeInfo{Tier: "gold", Title: "Creator"},
			Decorations:            &api.DecorationsInfo{AvatarFrame: "f1"},
			Lifecycle:              &api.LifecycleInfo{State: "memorialized"},
		},
	}
	enq := &fakeEnqueuer{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:         st,
		Names:         fakeNames{},
		Guard:         fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
		PurposeUpload: fakeBannerSigner{},
		Jobs:          enq,
		ServerRootURL: "https://doki.example",
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Public profile emits X-Robots-Tag indexing headers and hydrates badge/decorations/lifecycle.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/20", nil)
	req.SetPathValue("uid", "20")
	rec := httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Robots-Tag") != "noindex, nofollow, noai, noimageai" || !strings.Contains(rec.Body.String(), `"memorialized"`) {
		t.Fatalf("unexpected public profile: code=%d robots=%q body=%s", rec.Code, rec.Header().Get("X-Robots-Tag"), rec.Body.String())
	}

	// 2. Banner upload session returns 201 Created with signed grant.
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/banner/upload-sessions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/banner/upload-sessions", nil))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"uploadUrl":"https://uploads.example/banner"`) {
		t.Fatalf("unexpected banner upload: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Banner crop validation rejects out-of-range zoom.
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/profile"].ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/api/v1/me/profile", strings.NewReader(`{"bannerCrop":{"focusX":0.5,"focusY":0.5,"zoom":5}}`)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid banner crop zoom, got %d", rec.Code)
	}

	// 4. Onboarding recommendations + completion.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/onboarding/recommendations"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/onboarding/recommendations", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"bob"`) {
		t.Fatalf("unexpected onboarding recommendations: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/onboarding"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/onboarding", strings.NewReader(`{"interestTagIds":[1,2],"followUids":[20]}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"followedCount":1`) {
		t.Fatalf("unexpected onboarding complete: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Pinned works max-3 and ownership enforcement.
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/space/pinned-works"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/space/pinned-works", strings.NewReader(`{"works":[{"kind":"video","targetId":"1"},{"kind":"video","targetId":"2"},{"kind":"video","targetId":"3"},{"kind":"video","targetId":"4"}]}`)))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on >3 pinned works, got %d", rec.Code)
	}
	st.pinnedErr = api.ErrWorkNotOwned
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/space/pinned-works"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/space/pinned-works", strings.NewReader(`{"works":[{"kind":"video","targetId":"1"}]}`)))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"profiles.work_not_owned"`) {
		t.Fatalf("expected 403 work_not_owned, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. External links PUT + async verify enqueue.
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/external-links"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/external-links", strings.NewReader(`{"links":[{"label":"Blog","url":"https://alice.example","verifyMethod":"rel_me"}]}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dnsRecordHost":"_dokidoki-verify.alice.example"`) {
		t.Fatalf("unexpected put external links: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/me/external-links/lnk-1/verify", nil)
	req.SetPathValue("linkId", "lnk-1")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/external-links/{linkId}/verify"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || enq.lastReq.Kind != "profiles.verify_extlink" || !strings.Contains(rec.Body.String(), `"queued":true`) {
		t.Fatalf("unexpected queued verify: %d req=%+v body=%s", rec.Code, enq.lastReq, rec.Body.String())
	}

	// 7. Inline fallback verification when Jobs enqueuer is absent.
	routesInline := fakeRoutes{}
	hInline := Handlers{
		Store:         st,
		Names:         fakeNames{},
		Guard:         fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
		SafeHTTP:      fakeSafeHTTP{body: `<a rel="me" href="https://doki.example/@alice">Me</a>`},
		ServerRootURL: "https://doki.example",
	}
	if err := hInline.Register(routesInline); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/me/external-links/lnk-1/verify", nil)
	req.SetPathValue("linkId", "lnk-1")
	rec = httptest.NewRecorder()
	routesInline["POST /api/v1/me/external-links/{linkId}/verify"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastLinkStat != "verified" || !strings.Contains(rec.Body.String(), `"queued":false`) {
		t.Fatalf("unexpected inline verify: %d stat=%q body=%s", rec.Code, st.lastLinkStat, rec.Body.String())
	}

	// 8. Status & Mood PUT/DELETE.
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/status"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/status", strings.NewReader(`{"code":"busy","label":"Coding"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"busy"`) {
		t.Fatalf("unexpected status put: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/status"].ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/me/status", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 status delete, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/mood"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/me/mood", strings.NewReader(`{"text":"Listening to synthwave","ttlHours":12}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Listening to synthwave"`) {
		t.Fatalf("unexpected mood put: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/mood"].ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/me/mood", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 mood delete, got %d", rec.Code)
	}

	// 9. Visitors POST / GET / DELETE.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/users/20/visits", nil)
	req.SetPathValue("uid", "20")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/users/{uid}/visits"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || !st.visitRecorded {
		t.Fatalf("expected 204 visit record: %d recorded=%v", rec.Code, st.visitRecorded)
	}
	st.invisible = true
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/space/visitors"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/space/visitors", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"invisibleVisit":true`) {
		t.Fatalf("unexpected invisible visitors list: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/space/visitors/20", nil)
	req.SetPathValue("visitorUid", "20")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/space/visitors/{visitorUid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 delete visitor, got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/space/visitors"].ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/me/space/visitors", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 clear visitors, got %d", rec.Code)
	}
}

type stubProfileGovernance struct {
	violation string
}

func (g stubProfileGovernance) CheckTargetAction(context.Context, string, int64, string) (string, error) {
	return g.violation, nil
}
func (g stubProfileGovernance) CheckRoleAssignment(context.Context, string, int64, []string) (string, error) {
	return "", nil
}
func (g stubProfileGovernance) IsProtectedRole(string) bool { return false }

func TestProfilesAdminGovernanceGuardrails(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Store:      &fakeStore{},
		Guard:      fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:  stubResponder{},
		Governance: stubProfileGovernance{violation: "self_action_forbidden"},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users/10/profile/clear", nil)
	req.SetPathValue("uid", "10")
	rec := httptest.NewRecorder()
	routes["POST /api/v1/admin/users/{uid}/profile/clear"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"profiles.self_action_forbidden"`) {
		t.Fatalf("expected 409 profiles.self_action_forbidden, got %d %s", rec.Code, rec.Body.String())
	}
}

type stubAvatarSigner struct {
	url string
	key string
	err error
}

func (s stubAvatarSigner) AvatarUpload(_ context.Context, _ int64) (string, string, error) {
	return s.url, s.key, s.err
}

type denySigningAdmission struct{}

func (denySigningAdmission) Begin(context.Context, admission.Class, admission.Subject) (func(), bool) {
	return func() {}, false
}
func (denySigningAdmission) AllowOrigin(context.Context, admission.Class) bool {
	return false
}

func TestProfilesAvatarUploadSessionHandler(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Store:        &fakeStore{},
		Guard:        fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:    stubResponder{},
		AvatarUpload: stubAvatarSigner{url: "https://upload.example/avatar", key: "avatars/10/a.png"},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	routes["POST /api/v1/avatars/upload-sessions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"avatars/10/a.png"`) {
		t.Fatalf("expected 201 avatar upload grant, got %d %s", rec.Code, rec.Body.String())
	}

	routesDenied := fakeRoutes{}
	hDenied := Handlers{
		Store:        &fakeStore{},
		Guard:        fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:    stubResponder{},
		Admission:    denySigningAdmission{},
		AvatarUpload: stubAvatarSigner{url: "https://upload.example/avatar", key: "avatars/10/a.png"},
	}
	if err := hDenied.Register(routesDenied); err != nil {
		t.Fatal(err)
	}
	recDenied := httptest.NewRecorder()
	routesDenied["POST /api/v1/avatars/upload-sessions"].ServeHTTP(recDenied, httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil))
	if recDenied.Code != http.StatusTooManyRequests || !strings.Contains(recDenied.Body.String(), `"avatars.signing_denied"`) {
		t.Fatalf("expected 429 avatars.signing_denied, got %d %s", recDenied.Code, recDenied.Body.String())
	}

	routesFail := fakeRoutes{}
	hFail := Handlers{
		Store:        &fakeStore{},
		Guard:        fakeGuard{principal: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:    stubResponder{},
		AvatarUpload: stubAvatarSigner{err: errors.New("upstream down")},
	}
	if err := hFail.Register(routesFail); err != nil {
		t.Fatal(err)
	}
	recFail := httptest.NewRecorder()
	routesFail["POST /api/v1/avatars/upload-sessions"].ServeHTTP(recFail, httptest.NewRequest(http.MethodPost, "/api/v1/avatars/upload-sessions", nil))
	if recFail.Code != http.StatusServiceUnavailable || !strings.Contains(recFail.Body.String(), `"avatars.signing_failed"`) {
		t.Fatalf("expected 503 avatars.signing_failed, got %d %s", recFail.Code, recFail.Body.String())
	}
}
