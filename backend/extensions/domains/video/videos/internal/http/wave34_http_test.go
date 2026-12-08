package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/heatmap"
)

type wave34VideoStore struct {
	fakeVideoStore
	unlockValid bool
	unlockRes   api.UnlockResult
	unlockErr   error
	part        api.VideoPart
}

func (s *wave34VideoStore) VerifyUnlockToken(_ context.Context, _, tok string) (bool, error) {
	return s.unlockValid && tok == "valid-tok", nil
}
func (s *wave34VideoStore) UnlockWithPassword(_ context.Context, _, pw string, now int64) (api.UnlockResult, error) {
	if s.unlockErr != nil {
		return api.UnlockResult{}, s.unlockErr
	}
	if pw != "pass1234" {
		return api.UnlockResult{}, api.ErrInvalidPassword
	}
	return api.UnlockResult{AccessToken: "valid-tok", ExpiresAt: now + int64((24 * time.Hour).Milliseconds())}, nil
}
func (s *wave34VideoStore) UpdatePartChapters(_ context.Context, in api.UpdatePartChaptersInput) (api.VideoPart, error) {
	s.part = api.VideoPart{PartID: in.PartID, Duration: 120, Chapters: in.Chapters, Segments: in.Segments}
	return s.part, nil
}
func (s *wave34VideoStore) SubmitDraft(_ context.Context, _, _ string, _ int64) (api.Video, error) {
	s.draft.Status = api.StatusPending
	return s.draft, nil
}
func (s *wave34VideoStore) SchedulePublish(_ context.Context, _, _ string, at, _ int64) (api.Video, error) {
	s.draft.ScheduledPublishAt = at
	return s.draft, nil
}
func (s *wave34VideoStore) CancelSchedule(_ context.Context, _, _ string, _ int64) (api.Video, error) {
	s.draft.ScheduledPublishAt = 0
	s.draft.Status = api.StatusDraft
	return s.draft, nil
}

type stubPrivacy struct{ priv InteractionPrivacy }

func (p stubPrivacy) InteractionPrivacy(context.Context, string) (InteractionPrivacy, error) {
	return p.priv, nil
}

func TestExtendedAndHeatmapHTTPFlows(t *testing.T) {
	st := &wave34VideoStore{unlockValid: true}
	st.draft = api.Video{
		VideoUUID:       "01950000-0000-7000-8000-000000000200",
		VideoID:         77,
		Status:          api.StatusPublished,
		Visibility:      api.VisibilityPassword,
		AuthorAccountID: "author-1",
		AuthorUID:       1,
		Duration:        120,
		Parts:           []api.VideoPart{{PartID: 1, Title: "P1", Link: "s1", Duration: 120}},
	}

	routes := fakeRoutes{}
	viewerGuard := fakeGuard{p: access.Principal{AccountID: "viewer-2", UID: 2}}
	ownerGuard := fakeGuard{p: access.Principal{AccountID: "author-1", UID: 1}}

	base := Handlers{
		Store:     st,
		Privacy:   stubPrivacy{priv: InteractionPrivacy{DisallowSearchIndexing: true, DisallowAICrawling: true}},
		Guard:     viewerGuard,
		Responder: stubResponder{},
	}
	if err := base.Register(routes); err != nil {
		t.Fatal(err)
	}

	extRoutes := fakeRoutes{}
	ext := ExtendedHandlers{
		Store:     st,
		Guard:     ownerGuard,
		Responder: stubResponder{},
	}
	if err := ext.Register(extRoutes); err != nil {
		t.Fatal(err)
	}
	if len(extRoutes) != 15 {
		t.Fatalf("expected 15 extended routes, got %d", len(extRoutes))
	}

	hmBuf := heatmap.New(nil, nil, nil, heatmap.Settings{})
	hmRoutes := fakeRoutes{}
	hm := HeatmapHandlers{
		Store:     st,
		Buffer:    hmBuf,
		Guard:     viewerGuard,
		Responder: stubResponder{},
	}
	if err := hm.Register(hmRoutes); err != nil {
		t.Fatal(err)
	}
	if len(hmRoutes) != 2 {
		t.Fatalf("expected 2 heatmap routes, got %d", len(hmRoutes))
	}

	// 1. Password-protected GET without token returns 403 videos.password_required.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/videos/77", nil)
	req.SetPathValue("videoRef", "77")
	rec := httptest.NewRecorder()
	routes["GET /api/v1/videos/{videoRef}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "videos.password_required") {
		t.Fatalf("expected 403 password_required, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Unlock endpoint returns signed token; GET with X-Video-Access-Token succeeds with X-Robots-Tag!
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/77/unlock", strings.NewReader(`{"password":"pass1234"}`))
	req.SetPathValue("videoRef", "77")
	rec = httptest.NewRecorder()
	extRoutes["POST /api/v1/videos/{videoRef}/unlock"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accessToken":"valid-tok"`) {
		t.Fatalf("unlock failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/77", nil)
	req.SetPathValue("videoRef", "77")
	req.Header.Set("X-Video-Access-Token", "valid-tok")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos/{videoRef}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("unlocked GET failed: %d robots=%q body=%s", rec.Code, rec.Header().Get("X-Robots-Tag"), rec.Body.String())
	}

	// 3. Heatmap POST + GET with valid unlock token.
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/77/parts/1/heatmap-events", strings.NewReader(`{"events":[{"bucket":42,"kind":"replay"},{"bucket":42,"kind":"seek"},{"bucket":10,"kind":"seek"}]}`))
	req.SetPathValue("videoRef", "77")
	req.SetPathValue("partId", "1")
	req.Header.Set("X-Video-Access-Token", "valid-tok")
	rec = httptest.NewRecorder()
	hmRoutes["POST /api/v1/videos/{videoRef}/parts/{partId}/heatmap-events"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("heatmap events post failed: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/77/parts/1/heatmap", nil)
	req.SetPathValue("videoRef", "77")
	req.SetPathValue("partId", "1")
	req.Header.Set("X-Video-Access-Token", "valid-tok")
	rec = httptest.NewRecorder()
	hmRoutes["GET /api/v1/videos/{videoRef}/parts/{partId}/heatmap"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"totalSamples":3`) || !strings.Contains(rec.Body.String(), `"peakBuckets":[42]`) {
		t.Fatalf("heatmap get unexpected: %d %s", rec.Code, rec.Body.String())
	}

	// 4. PUT chapters works for owner.
	req = httptest.NewRequest(http.MethodPut, "/api/v1/videos/77/parts/1/chapters", strings.NewReader(`{"chapters":[{"title":"Opening","startSeconds":0,"endSeconds":30}]}`))
	req.SetPathValue("videoRef", "77")
	req.SetPathValue("partId", "1")
	rec = httptest.NewRecorder()
	extRoutes["PUT /api/v1/videos/{videoRef}/parts/{partId}/chapters"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Opening"`) {
		t.Fatalf("put chapters failed: %d %s", rec.Code, rec.Body.String())
	}
}

type adminAccountsStub struct{}

func (adminAccountsStub) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	if id == "admin-1" {
		return AccountSummary{AccountID: id, UID: 99, Roles: []string{"admin"}}, true, nil
	}
	return AccountSummary{}, false, nil
}
func (adminAccountsStub) ByUID(context.Context, int64) (AccountSummary, bool, error) {
	return AccountSummary{}, false, nil
}
func (adminAccountsStub) BatchByAccountIDs(context.Context, []string) (map[string]AccountSummary, error) {
	return nil, nil
}
func (adminAccountsStub) BatchByUIDs(context.Context, []int64) (map[int64]AccountSummary, error) {
	return nil, nil
}

type chapterAuthCheckStore struct {
	wave34VideoStore
	lastIsAdmin bool
}

func (s *chapterAuthCheckStore) UpdatePartChapters(_ context.Context, in api.UpdatePartChaptersInput) (api.VideoPart, error) {
	s.lastIsAdmin = in.IsAdmin
	if in.ActorAccountID != s.draft.AuthorAccountID && !in.IsAdmin {
		return api.VideoPart{}, api.ErrForbidden
	}
	return s.wave34VideoStore.UpdatePartChapters(context.Background(), in)
}

func TestPutPartChaptersRejectsAdminPATOnForeignVideo(t *testing.T) {
	st := &chapterAuthCheckStore{}
	st.draft = api.Video{
		VideoUUID:       "01950000-0000-7000-8000-000000000201",
		VideoID:         88,
		Status:          api.StatusPublished,
		AuthorAccountID: "victim-1",
		AuthorUID:       10,
		Duration:        120,
		Parts:           []api.VideoPart{{PartID: 1, Title: "P1", Link: "s1", Duration: 120}},
	}
	extRoutes := fakeRoutes{}
	ext := ExtendedHandlers{
		Store:     st,
		Accounts:  adminAccountsStub{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "admin-1", UID: 99, AuthMethod: access.AuthPAT, ScopeList: "videos:write"}},
		Responder: stubResponder{},
	}
	if err := ext.Register(extRoutes); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/videos/88/parts/1/chapters", strings.NewReader(`{"chapters":[{"title":"Hijacked","startSeconds":0,"endSeconds":10}]}`))
	req.SetPathValue("videoRef", "88")
	req.SetPathValue("partId", "1")
	rec := httptest.NewRecorder()
	extRoutes["PUT /api/v1/videos/{videoRef}/parts/{partId}/chapters"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || st.lastIsAdmin {
		t.Fatalf("admin PAT must not bypass video ownership: status=%d isAdmin=%v body=%s", rec.Code, st.lastIsAdmin, rec.Body.String())
	}
}
