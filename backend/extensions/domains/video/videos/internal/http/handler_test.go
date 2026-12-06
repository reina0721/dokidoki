package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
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
func (g fakeGuard) EvaluateCompliance(_ context.Context, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, error) {
	return access.ComplianceDecision{Allowed: true}, nil
}
func (g fakeGuard) CheckCompliance(_ http.ResponseWriter, _ *http.Request, _ *access.Principal, _ string, _ bool) (access.ComplianceDecision, bool) {
	return access.ComplianceDecision{Allowed: true}, true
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

type fakeHistory struct{ watches int }

func (f *fakeHistory) RecordWatch(context.Context, string, int64, int64, time.Time) error {
	f.watches++
	return nil
}
func (f *fakeHistory) RecordHistory(context.Context, string, int64, int64, time.Time) error {
	return nil
}
func (f *fakeHistory) RecordHistoryWithTitle(context.Context, string, int64, int64, string, time.Time) error {
	return nil
}

type fakeVideoStore struct {
	draft       api.Video
	published   []api.Video
	lastListReq api.ListQuery
}

func (f *fakeVideoStore) CreateDraft(_ context.Context, in api.CreateDraftInput) (api.Video, error) {
	part := in.Partition
	if part == "" {
		part = in.Category
	}
	f.draft = api.Video{
		VideoUUID:       "01950000-0000-7000-8000-000000000100",
		Status:          api.StatusPending,
		Title:           in.Title,
		Category:        in.Category,
		Partition:       part,
		SubPartition:    in.SubPartition,
		Duration:        in.Duration,
		Parts:           in.Parts,
		AuthorAccountID: in.AuthorAccountID,
		AuthorUID:       in.AuthorUID,
	}
	return f.draft, nil
}
func (f *fakeVideoStore) UpdateVideo(_ context.Context, in api.UpdateVideoInput) (api.Video, error) {
	if in.Title != nil {
		f.draft.Title = *in.Title
	}
	if in.Category != nil {
		f.draft.Category = *in.Category
	}
	if in.Partition != nil {
		f.draft.Partition = *in.Partition
	}
	if in.SubPartition != nil {
		f.draft.SubPartition = *in.SubPartition
	}
	return f.draft, nil
}
func (f *fakeVideoStore) RejectDraft(_ context.Context, in api.RejectInput) (api.Video, error) {
	f.draft.Status = api.StatusRejected
	f.draft.RejectReason = in.Reason
	return f.draft, nil
}
func (f *fakeVideoStore) ListByAuthor(context.Context, string, string, int, int) ([]api.Video, int64, error) {
	return []api.Video{f.draft}, 1, nil
}
func (f *fakeVideoStore) ApproveDraft(_ context.Context, in api.ApproveInput) (api.Video, error) {
	vidID := int64(42)
	if in.AssignVideoID != nil {
		vidID = *in.AssignVideoID
	}
	sc, _ := shortcode.Encode(vidID)
	f.draft.VideoID = vidID
	f.draft.ShortCode = sc
	f.draft.Status = api.StatusPublished
	return f.draft, nil
}
func (f *fakeVideoStore) DeleteByUUID(context.Context, string, string, bool, int64) (int64, error) {
	return 42, nil
}
func (f *fakeVideoStore) GetByRef(context.Context, string, bool) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) ListPublished(_ context.Context, q api.ListQuery) ([]api.Video, int64, error) {
	f.lastListReq = q
	if len(f.published) == 0 {
		return []api.Video{f.draft}, 1, nil
	}
	var out []api.Video
	for _, v := range f.published {
		effPart := v.Partition
		if effPart == "" {
			effPart = v.Category
		}
		if q.Partition != "" && effPart != q.Partition {
			continue
		}
		if q.SubPartition != "" && v.SubPartition != q.SubPartition {
			continue
		}
		if q.Category != "" && v.Category != q.Category && effPart != q.Category {
			continue
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}
func (f *fakeVideoStore) ListPending(context.Context, int, int) ([]api.Video, int64, error) {
	return []api.Video{f.draft}, 1, nil
}
func (f *fakeVideoStore) Resolve(context.Context, string) (api.ResolvedVideo, bool, error) {
	return api.ResolvedVideo{VideoUUID: f.draft.VideoUUID, VideoID: f.draft.VideoID, ShortCode: f.draft.ShortCode, Published: true}, true, nil
}
func (f *fakeVideoStore) BatchByRefs(context.Context, []string) (map[string]api.VideoCard, error) {
	return nil, nil
}
func (f *fakeVideoStore) SubmitDraft(context.Context, string, string, int64) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) SchedulePublish(context.Context, string, string, int64, int64) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) CancelSchedule(context.Context, string, string, int64) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) ListShortsCursor(context.Context, api.ShortsCursorQuery) ([]api.Video, bool, error) {
	return nil, false, nil
}
func (f *fakeVideoStore) ListActiveStories(context.Context, api.StoriesQuery) ([]api.Video, int64, error) {
	return nil, 0, nil
}
func (f *fakeVideoStore) ListMyArchivedStories(context.Context, string, int64, int, int) ([]api.Video, int64, error) {
	return nil, 0, nil
}
func (f *fakeVideoStore) UnlockWithPassword(context.Context, string, string, int64) (api.UnlockResult, error) {
	return api.UnlockResult{}, nil
}
func (f *fakeVideoStore) InviteCollaborator(context.Context, api.InviteCollaboratorInput) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) RemoveCollaborator(context.Context, string, string, int64, int64) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) ListMyCollaborations(context.Context, string, string, int, int) ([]api.CollaborationEntry, int64, error) {
	return nil, 0, nil
}
func (f *fakeVideoStore) RespondCollaboration(context.Context, string, string, int64, bool, int64) (api.Video, error) {
	return f.draft, nil
}
func (f *fakeVideoStore) UpdatePartChapters(context.Context, api.UpdatePartChaptersInput) (api.VideoPart, error) {
	return api.VideoPart{}, nil
}
func (f *fakeVideoStore) PublishDueScheduled(context.Context, int64) (int, error) { return 0, nil }
func (f *fakeVideoStore) ExpireDueStories(context.Context, int64) (int, error)    { return 0, nil }
func (f *fakeVideoStore) ResolveAccess(context.Context, string) (api.VideoAccessInfo, bool, error) {
	return api.VideoAccessInfo{}, false, nil
}
func (f *fakeVideoStore) VerifyUnlockToken(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f *fakeVideoStore) ListWorksForSpace(context.Context, content.SpaceQuery, bool, int64) ([]content.WorkSummary, bool, error) {
	return nil, false, nil
}
func (f *fakeVideoStore) CountWorksForSpace(context.Context, content.SpaceQuery, bool, int64) (int64, error) {
	return 0, nil
}
func (f *fakeVideoStore) ResolveWorksForSpace(context.Context, string, []string, func(context.Context, string) (bool, error), int64) (map[string]content.WorkSummary, error) {
	return nil, nil
}
func (f *fakeVideoStore) BatchResolveEmbeds(context.Context, string, []string, func(context.Context, string) (bool, error), int64) (map[string]content.EmbedCard, error) {
	return nil, nil
}
func (f *fakeVideoStore) ListFeedVideos(context.Context, content.FeedQuery, int64) ([]content.FeedItem, bool, error) {
	return nil, false, nil
}
func (f *fakeVideoStore) SearchLocalVideos(context.Context, content.SearchFallbackQuery, int64) ([]content.SearchItem, error) {
	return nil, nil
}
func (f *fakeVideoStore) PublishFromStudio(context.Context, string, string, []byte, int64) (string, error) {
	return f.draft.VideoUUID, nil
}
func (f *fakeVideoStore) ExportAccountVideos(context.Context, string) ([]byte, error) {
	return []byte(`{"videos":[]}`), nil
}
func (f *fakeVideoStore) CleanupAccountVideos(context.Context, string, int64) error { return nil }

type fakeStreams struct{}

func (fakeStreams) ReserveFor(context.Context, int64, StreamRequest) (string, error) {
	return "https://uploads.example/tus/123", nil
}

func TestVideosD4DraftPublishPureReadAndTUS(t *testing.T) {
	st := &fakeVideoStore{}
	hist := &fakeHistory{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     st,
		History:   hist,
		Streams:   fakeStreams{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 13 {
		t.Fatalf("expected 13 videos routes, got %d", len(routes))
	}

	// 1. Draft creation binds ONLY videoUuid (videoId omitted!)
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/videos", strings.NewReader(`{"title":"First Video","duration":120.5,"parts":[{"title":"P1","link":"stream-1"}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"videoUuid":"01950000-0000-7000-8000-000000000100"`) || strings.Contains(rec.Body.String(), `"videoId":`) {
		t.Fatalf("draft must bind videoUuid without videoId: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Admin approve allocates custom videoId 888 and emits DK1 shortcode
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/videos/01950000-0000-7000-8000-000000000100/approve", strings.NewReader(`{"assignVideoId":888}`))
	req.SetPathValue("videoUuid", "01950000-0000-7000-8000-000000000100")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/videos/{videoUuid}/approve"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"videoId":888`) || !strings.Contains(rec.Body.String(), `"shortCode":"DK1`) {
		t.Fatalf("approve must assign videoId + shortCode: %d %s", rec.Code, rec.Body.String())
	}

	// 3. GET /api/v1/videos/{videoRef} is a PURE READ (zero watch writes!)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/888", nil)
	req.SetPathValue("videoRef", "888")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos/{videoRef}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || hist.watches != 0 {
		t.Fatalf("GET must be pure read: code=%d watches=%d", rec.Code, hist.watches)
	}

	// 4. POST /api/v1/videos/{videoRef}/views records watch explicitly -> 204
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/888/views", nil)
	req.SetPathValue("videoRef", "888")
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/views"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || hist.watches != 1 {
		t.Fatalf("POST views must record watch: code=%d watches=%d", rec.Code, hist.watches)
	}

	// 5. TUS upload session rejects fileSizeBytes <= 0 and succeeds on positive size
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/upload-sessions", strings.NewReader(`{"fileSizeBytes":0}`))
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/upload-sessions"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans on 0-byte TUS upload: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/upload-sessions"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/videos/upload-sessions", strings.NewReader(`{"fileSizeBytes":4096}`)))
	if rec.Code != http.StatusCreated || rec.Header().Get("Location") != "https://uploads.example/tus/123" {
		t.Fatalf("unexpected upload grant: %d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVideosPartitionSubPartitionAndCategoryFiltering(t *testing.T) {
	st := &fakeVideoStore{
		published: []api.Video{
			{VideoUUID: "v-1", VideoID: 1, Status: api.StatusPublished, Title: "Go Microkernel", Category: "tech", Partition: "tech", SubPartition: "golang", AuthorAccountID: "acct-1", AuthorUID: 10},
			{VideoUUID: "v-2", VideoID: 2, Status: api.StatusPublished, Title: "Rust Async", Category: "tech", Partition: "tech", SubPartition: "rust", AuthorAccountID: "acct-1", AuthorUID: 10},
			{VideoUUID: "v-3", VideoID: 3, Status: api.StatusPublished, Title: "Legacy Anime AMV", Category: "anime", AuthorAccountID: "acct-1", AuthorUID: 10},
		},
	}
	routes := fakeRoutes{}
	h := Handlers{
		Store:     st,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Create draft omitting partition -> backward-compatible fallback populates partition from category!
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/videos", strings.NewReader(`{"title":"Fallback Test","category":"music","duration":60,"parts":[{"title":"P1","link":"s1"}]}`)))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"partition":"music"`) {
		t.Fatalf("expected partition fallback from category: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Patch partition + subPartition explicitly.
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/videos/01950000-0000-7000-8000-000000000100", strings.NewReader(`{"partition":"gaming","subPartition":"indie"}`))
	req.SetPathValue("videoUuid", "01950000-0000-7000-8000-000000000100")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/videos/{videoUuid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"partition":"gaming"`) || !strings.Contains(rec.Body.String(), `"subPartition":"indie"`) {
		t.Fatalf("expected updated partition & subPartition: %d %s", rec.Code, rec.Body.String())
	}

	// 3. GET /api/v1/videos?partition=tech&subPartition=golang filters strictly to v-1.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/videos?partition=tech&subPartition=golang", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Go Microkernel"`) || strings.Contains(rec.Body.String(), `"Rust Async"`) || st.lastListReq.Partition != "tech" || st.lastListReq.SubPartition != "golang" {
		t.Fatalf("partition+subPartition filter mismatch: %d %s req=%+v", rec.Code, rec.Body.String(), st.lastListReq)
	}

	// 4. GET /api/v1/videos?partition=anime matches legacy video v-3 via Category fallback!
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/videos?partition=anime", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Legacy Anime AMV"`) || !strings.Contains(rec.Body.String(), `"partition":"anime"`) {
		t.Fatalf("legacy category fallback filter mismatch: %d %s", rec.Code, rec.Body.String())
	}

	// 5. GET /api/v1/videos?category=tech matches tech videos.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/videos?category=tech", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Go Microkernel"`) || !strings.Contains(rec.Body.String(), `"Rust Async"`) || st.lastListReq.Category != "tech" {
		t.Fatalf("category filter mismatch: %d %s req=%+v", rec.Code, rec.Body.String(), st.lastListReq)
	}

	// 6. Overly long partition query parameter rejected with 422.
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/videos?partition="+strings.Repeat("a", 65), nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for >64-rune partition query, got %d %s", rec.Code, rec.Body.String())
	}
}
