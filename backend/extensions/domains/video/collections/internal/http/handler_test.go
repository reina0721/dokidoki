package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/collections/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p *access.Principal }

func (g fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.p) }
}
func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, *g.p) }
}
func (g fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, *g.p) }
}
func (g fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, *g.p) }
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
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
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

type fakePurposeUpload struct{ lastPurpose string }

func (f *fakePurposeUpload) SignDirectUpload(_ context.Context, owner, purpose, _ string, _ int64) (DirectUploadGrant, error) {
	f.lastPurpose = purpose
	return DirectUploadGrant{AssetKey: purpose + "-" + owner, UploadURL: "https://uploads.example/put", Method: "PUT"}, nil
}

type fakeVideoCards struct{}

func (fakeVideoCards) BatchByRefs(context.Context, []string) (map[string]VideoCard, error) {
	return map[string]VideoCard{
		"vid-1": {VideoUUID: "vid-1", VideoID: 42, Title: "Episode One", Cover: "c1", Duration: 100},
	}, nil
}

type fakeVideoAccess struct{}

func (fakeVideoAccess) ResolveAccess(_ context.Context, ref string) (VideoAccessInfo, bool, error) {
	if ref == "vid-1" {
		return VideoAccessInfo{VideoUUID: "vid-1", Status: "published", Visibility: "public"}, true, nil
	}
	return VideoAccessInfo{}, false, nil
}
func (fakeVideoAccess) VerifyUnlockToken(context.Context, string, string) (bool, error) {
	return false, nil
}

type memColStore struct {
	col api.Collection
}

func (m *memColStore) Create(_ context.Context, in api.CreateInput) (api.Collection, error) {
	m.col = api.Collection{
		CollectionID:   "01950000-0000-7000-8000-000000000500",
		OwnerAccountID: in.OwnerAccountID,
		OwnerUID:       in.OwnerUID,
		Kind:           in.Kind,
		Title:          in.Title,
		Visibility:     in.Visibility,
		Seasons:        in.Seasons,
	}
	return m.col, nil
}
func (m *memColStore) GetByID(context.Context, string) (api.Collection, error) { return m.col, nil }
func (m *memColStore) Update(_ context.Context, in api.UpdateInput) (api.Collection, error) {
	if in.Title != nil {
		m.col.Title = *in.Title
	}
	return m.col, nil
}
func (m *memColStore) Delete(context.Context, string, string, int64) error { return nil }
func (m *memColStore) ReplaceSeasons(_ context.Context, _, _ string, seasons []api.Season, _ int64) (api.Collection, error) {
	m.col.Seasons = seasons
	return m.col, nil
}
func (m *memColStore) Subscribe(_ context.Context, id, _ string, _ int64) (api.SubscriptionResult, error) {
	m.col.SubscriberCount++
	return api.SubscriptionResult{CollectionID: id, Subscribed: true, SubscriberCount: m.col.SubscriberCount}, nil
}
func (m *memColStore) Unsubscribe(_ context.Context, id, _ string) (api.SubscriptionResult, error) {
	if m.col.SubscriberCount > 0 {
		m.col.SubscriberCount--
	}
	return api.SubscriptionResult{CollectionID: id, Subscribed: false, SubscriberCount: m.col.SubscriberCount}, nil
}
func (m *memColStore) IsSubscribed(context.Context, string, string) (bool, error) { return true, nil }
func (m *memColStore) ListSubscriptions(context.Context, string, int, int) ([]api.SubscriptionEntry, int64, error) {
	return []api.SubscriptionEntry{{Collection: m.col}}, 1, nil
}
func (m *memColStore) ListByOwnerUID(context.Context, int64, bool, int, int) ([]api.Collection, int64, error) {
	return []api.Collection{m.col}, 1, nil
}
func (m *memColStore) BatchResolveEmbeds(context.Context, string, []string) (map[string]content.EmbedCard, error) {
	return nil, nil
}
func (m *memColStore) ExportAccountData(context.Context, string) ([]byte, error) { return nil, nil }

func TestCollectionsHTTPRoutesFlow(t *testing.T) {
	st := &memColStore{}
	signer := &fakePurposeUpload{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:         st,
		VideoAccess:   fakeVideoAccess{},
		VideoCards:    fakeVideoCards{},
		PurposeUpload: signer,
		Guard:         fakeGuard{p: &access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 12 {
		t.Fatalf("expected 12 collections routes, got %d", len(routes))
	}

	// 1. Cover upload session uses purpose "collection-cover".
	rec := httptest.NewRecorder()
	routes["POST /api/v1/video-collections/cover-upload-sessions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/video-collections/cover-upload-sessions", nil))
	if rec.Code != http.StatusCreated || signer.lastPurpose != "collection-cover" {
		t.Fatalf("cover session failed: code=%d purpose=%q body=%s", rec.Code, signer.lastPurpose, rec.Body.String())
	}

	// 2. Create collection with valid video -> 201 and hydrated episode title!
	rec = httptest.NewRecorder()
	routes["POST /api/v1/video-collections"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/video-collections", strings.NewReader(`{"kind":"series","title":"My Series","seasons":[{"seasonNumber":1,"title":"S1","episodes":[{"videoUuid":"vid-1","episodeNumber":1,"sortOrder":1}]}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"videoTitle":"Episode One"`) {
		t.Fatalf("create collection failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Unknown video in PUT seasons returns 404 collections.video_not_found.
	req := httptest.NewRequest(http.MethodPut, "/api/v1/video-collections/01950000-0000-7000-8000-000000000500/seasons", strings.NewReader(`{"seasons":[{"seasonNumber":1,"title":"S1","episodes":[{"videoUuid":"missing-vid"}]}]}`))
	req.SetPathValue("collectionId", "01950000-0000-7000-8000-000000000500")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/video-collections/{collectionId}/seasons"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "collections.video_not_found") {
		t.Fatalf("expected 404 video_not_found, got %d %s", rec.Code, rec.Body.String())
	}

	// 4. Subscribe & list subscriptions & list user collections.
	req = httptest.NewRequest(http.MethodPut, "/api/v1/video-collections/01950000-0000-7000-8000-000000000500/subscription", nil)
	req.SetPathValue("collectionId", "01950000-0000-7000-8000-000000000500")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/video-collections/{collectionId}/subscription"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"subscriberCount":1`) {
		t.Fatalf("subscribe failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/video-collection-subscriptions"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/video-collection-subscriptions", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"My Series"`) {
		t.Fatalf("list subscriptions failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/users/10/video-collections", nil)
	req.SetPathValue("uid", "10")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/users/{uid}/video-collections"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"My Series"`) {
		t.Fatalf("list user collections failed: %d %s", rec.Code, rec.Body.String())
	}
}
