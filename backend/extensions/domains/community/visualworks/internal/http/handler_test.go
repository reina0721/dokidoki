package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/internal/visibility"
)

type fakeRoutes map[string]transport.Route

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r; return nil }

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type fakeGuard struct {
	principal  *access.Principal
	compliance access.ComplianceDecision
}

func (g *fakeGuard) Optional(next func(http.ResponseWriter, *http.Request, *access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r, g.principal) }
}
func (g *fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.principal == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r, *g.principal)
	}
}
func (g *fakeGuard) RequireActiveSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) RequirePermission(_ string, next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return g.RequireSession(next)
}
func (g *fakeGuard) EvaluateCompliance(_ context.Context, p *access.Principal, rating string, youthApproved bool) (access.ComplianceDecision, error) {
	if g.compliance != (access.ComplianceDecision{}) {
		return g.compliance, nil
	}
	if rating == access.RatingAdult && (p == nil || !p.AgeVerified || p.IsMinor) {
		return access.ComplianceDecision{Allowed: false, Code: "age_restricted"}, nil
	}
	if p != nil && p.YouthMode && !youthApproved {
		return access.ComplianceDecision{Allowed: false, Code: "youth_pool_only", YouthOnly: true}, nil
	}
	return access.ComplianceDecision{Allowed: true, YouthOnly: p != nil && p.YouthMode}, nil
}
func (g *fakeGuard) CheckCompliance(w http.ResponseWriter, r *http.Request, p *access.Principal, rating string, youthApproved bool) (access.ComplianceDecision, bool) {
	d, _ := g.EvaluateCompliance(r.Context(), p, rating, youthApproved)
	if !d.Allowed {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{Error: transport.ErrorBody{Code: "auth." + d.Code}})
		return d, false
	}
	return d, true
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
func (stubResponder) Created(w http.ResponseWriter, _ *http.Request, data any, meta ...*transport.Meta) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	var m *transport.Meta
	if len(meta) > 0 {
		m = meta[0]
	}
	_ = json.NewEncoder(w).Encode(transport.Envelope[any]{Data: data, Meta: m})
}
func (stubResponder) NoContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}
func (stubResponder) Error(w http.ResponseWriter, _ *http.Request, spec transport.ErrorSpec) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(spec.Status)
	_ = json.NewEncoder(w).Encode(transport.ErrorEnvelope{
		Error: transport.ErrorBody{Code: spec.Code, Message: spec.Message, Details: spec.Details},
	})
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

type fakeRuntimeCfg map[string][]byte

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	raw, ok := f[ns]
	return raw, 1, ok, nil
}

type fakePurposeUpload struct{ calls []string }

func (f *fakePurposeUpload) SignDirectUpload(_ context.Context, owner, purpose, ct string, maxBytes int64) (DirectUploadGrant, error) {
	f.calls = append(f.calls, owner+":"+purpose+":"+ct)
	return DirectUploadGrant{
		AssetKey:  purpose + "-" + owner + "-asset1.png",
		UploadURL: "https://storage.example/upload/" + purpose,
		Method:    http.MethodPut,
		Headers:   map[string]string{"Content-Type": ct},
		ExpiresAt: 1700000660000,
	}, nil
}

type fakeProcessing struct{ jobs []ImageProcessEnqueueInput }

func (f *fakeProcessing) EnqueueImageProcess(_ context.Context, in ImageProcessEnqueueInput) (string, error) {
	f.jobs = append(f.jobs, in)
	return "job-1", nil
}

type fakeAssetMeta map[string]store.AssetExtendedMetadata

func (f fakeAssetMeta) GetExtendedMetadata(_ context.Context, key string) (store.AssetExtendedMetadata, bool, error) {
	v, ok := f[key]
	return v, ok, nil
}
func (f fakeAssetMeta) BatchExtendedMetadata(_ context.Context, keys []string) (map[string]store.AssetExtendedMetadata, error) {
	out := map[string]store.AssetExtendedMetadata{}
	for _, k := range keys {
		if v, ok := f[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

type fakeObjectStore struct {
	lastPresign objectstore.PresignInput
}

func (f *fakeObjectStore) DriverName() string { return "fake" }
func (f *fakeObjectStore) PutObject(context.Context, objectstore.PutInput) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (f *fakeObjectStore) GetObject(context.Context, objectstore.GetInput) (objectstore.GetOutput, error) {
	return objectstore.GetOutput{}, nil
}
func (f *fakeObjectStore) HeadObject(context.Context, string) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (f *fakeObjectStore) DeleteObject(context.Context, string) error { return nil }
func (f *fakeObjectStore) ListPrefix(context.Context, string, int, string) (objectstore.ListOutput, error) {
	return objectstore.ListOutput{}, nil
}
func (f *fakeObjectStore) PresignPut(context.Context, objectstore.PresignInput) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (f *fakeObjectStore) PresignGet(_ context.Context, in objectstore.PresignInput) (objectstore.PresignGrant, error) {
	f.lastPresign = in
	return objectstore.PresignGrant{
		URL:       "https://cdn.example/dl/" + in.Key,
		Method:    http.MethodGet,
		ExpiresAt: time.UnixMilli(1700000300000).UTC(),
	}, nil
}
func (f *fakeObjectStore) InitMultipart(context.Context, string, string) (objectstore.MultipartInit, error) {
	return objectstore.MultipartInit{}, nil
}
func (f *fakeObjectStore) PresignUploadPart(context.Context, string, string, int32, time.Duration) (objectstore.PresignGrant, error) {
	return objectstore.PresignGrant{}, nil
}
func (f *fakeObjectStore) CompleteMultipart(context.Context, string, string, []objectstore.CompletedPart) (objectstore.ObjectInfo, error) {
	return objectstore.ObjectInfo{}, nil
}
func (f *fakeObjectStore) AbortMultipart(context.Context, string, string) error { return nil }

type fakeTags struct {
	canonMap  map[int64]int64
	expandMap map[int64][]int64
}

func (f fakeTags) CanonicalizeIDs(_ context.Context, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c, ok := f.canonMap[id]; ok {
			out = append(out, c)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}
func (f fakeTags) ExpandQueryIDs(_ context.Context, ids []int64, _ bool) ([]int64, error) {
	var out []int64
	for _, id := range ids {
		if exp, ok := f.expandMap[id]; ok {
			out = append(out, exp...)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}
func (f fakeTags) BatchCardsLocalized(_ context.Context, ids []int64, _ []string) (map[int64]ResolvedTagCard, error) {
	out := map[int64]ResolvedTagCard{}
	for _, id := range ids {
		out[id] = ResolvedTagCard{TagID: id, CanonicalTagID: id, DisplayName: "Tag-" + string(rune('A'+id%26)), DefaultLocale: "en"}
	}
	return out, nil
}

type fakeTopics struct{ linked []string }

func (f *fakeTopics) EnsureTopics(context.Context, []string, string, int64) (EnsureTopicResult, error) {
	return EnsureTopicResult{}, nil
}
func (f *fakeTopics) ExtractAndEnsure(context.Context, string, string, int64) (EnsureTopicResult, error) {
	return EnsureTopicResult{}, nil
}
func (f *fakeTopics) EnsureAndLinkWork(_ context.Context, names []string, kind, workID, _ string, _ int64, _, _ int64) (EnsureTopicResult, error) {
	f.linked = append(f.linked, kind+":"+workID+":"+strings.Join(names, ","))
	return EnsureTopicResult{LinkedCount: len(names)}, nil
}

type fakePrivacy map[string]visibility.InteractionPrivacy

func (f fakePrivacy) InteractionPrivacy(_ context.Context, accountID string) (visibility.InteractionPrivacy, error) {
	return f[accountID], nil
}

type fakeFollowing map[[2]string]bool

func (f fakeFollowing) IsFollowing(_ context.Context, a, b string) (bool, error) {
	return f[[2]string{a, b}], nil
}

type fakeEntitlements map[string]bool

func (f fakeEntitlements) CheckWorkAccess(_ context.Context, req entitlement.WorkAccessRequest) (entitlement.WorkAccessDecision, error) {
	if f[req.ViewerAccountID+":"+req.RequiredGate] {
		return entitlement.WorkAccessDecision{Allowed: true, Reason: "ok"}, nil
	}
	return entitlement.WorkAccessDecision{Allowed: false, Reason: "denied"}, nil
}
func (f fakeEntitlements) GetPlaybackPolicy(context.Context, string, string, string) (entitlement.PlaybackPolicy, error) {
	return entitlement.PlaybackPolicy{}, nil
}

type fakeAudit struct{ events []audit.Event }

func (f *fakeAudit) Record(_ context.Context, ev audit.Event) error {
	f.events = append(f.events, ev)
	return nil
}

type fakeContentFilter struct{ rejectWord string }

func (f fakeContentFilter) Check(_ context.Context, text string) contentfilter.Decision {
	if f.rejectWord != "" && strings.Contains(text, f.rejectWord) {
		return contentfilter.Decision{Action: contentfilter.ActionReject}
	}
	return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
}

type memStore struct {
	works      map[string]api.VisualWork
	series     map[string]api.MangaSeries
	syncCount  int
	lastPublic api.PublicListQuery
	seq        int
}

func newMemStore() *memStore {
	return &memStore{works: map[string]api.VisualWork{}, series: map[string]api.MangaSeries{}}
}

func (m *memStore) nextID(prefix string) string {
	m.seq++
	return prefix + "-" + string(rune('0'+m.seq))
}
func (m *memStore) CreateWork(_ context.Context, in api.CreateWorkInput) (api.VisualWork, error) {
	id := m.nextID("work")
	pages := make([]api.WorkPage, len(in.Pages))
	for i, p := range in.Pages {
		p.PageID = id + "-p" + string(rune('1'+i))
		p.PageOrder = i + 1
		pages[i] = p
	}
	w := api.VisualWork{
		WorkID:            id,
		AuthorAccountID:   in.AuthorAccountID,
		AuthorUID:         in.AuthorUID,
		Kind:              in.Kind,
		Title:             in.Title,
		Description:       in.Description,
		CoverKey:          in.CoverKey,
		SeriesID:          in.SeriesID,
		VolumeNumber:      in.VolumeNumber,
		ChapterNumber:     in.ChapterNumber,
		ReadingDirection:  in.ReadingDirection,
		Pages:             pages,
		PageCount:         len(pages),
		TagIDs:            in.TagIDs,
		Topics:            in.Topics,
		SensitivityRating: in.SensitivityRating,
		SpoilerReason:     in.SpoilerReason,
		AIGCDeclaration:   in.AIGCDeclaration,
		AIGCModelNote:     in.AIGCModelNote,
		Visibility:        in.Visibility,
		RequiredTierID:    in.RequiredTierID,
		DownloadPolicy:    in.DownloadPolicy,
		ScrubOriginalExif: in.ScrubOriginalExif,
		CommentPolicy:     in.CommentPolicy,
		Status:            in.Status,
		AgeRating:         in.AgeRating,
		YouthPoolApproved: in.YouthPoolApproved,
		CreatedAt:         in.Now,
		UpdatedAt:         in.Now,
	}
	m.works[id] = w
	return w, nil
}
func (m *memStore) GetWork(_ context.Context, id string) (api.VisualWork, error) {
	w, ok := m.works[id]
	if !ok {
		return api.VisualWork{}, api.ErrNotFound
	}
	return w, nil
}
func (m *memStore) BatchGetWorks(_ context.Context, ids []string) (map[string]api.VisualWork, error) {
	out := map[string]api.VisualWork{}
	for _, id := range ids {
		if w, ok := m.works[id]; ok {
			out[id] = w
		}
	}
	return out, nil
}
func (m *memStore) UpdateWork(_ context.Context, in api.UpdateWorkInput) (api.VisualWork, error) {
	w, ok := m.works[in.WorkID]
	if !ok {
		return api.VisualWork{}, api.ErrNotFound
	}
	if w.AuthorAccountID != in.ActorAccountID {
		return api.VisualWork{}, api.ErrForbidden
	}
	if in.Title != nil {
		w.Title = *in.Title
	}
	if in.DownloadPolicy != nil {
		w.DownloadPolicy = *in.DownloadPolicy
	}
	m.works[in.WorkID] = w
	return w, nil
}
func (m *memStore) DeleteWork(_ context.Context, id, actor string, _ bool, _ int64) error {
	w, ok := m.works[id]
	if !ok {
		return api.ErrNotFound
	}
	if w.AuthorAccountID != actor {
		return api.ErrForbidden
	}
	delete(m.works, id)
	return nil
}
func (m *memStore) SyncPagesMetadata(_ context.Context, id string, pages []api.WorkPage, colors []string, primary string, _ int64) error {
	w, ok := m.works[id]
	if !ok {
		return nil
	}
	w.Pages = pages
	w.DominantColors = colors
	w.PrimaryColorHex = primary
	m.works[id] = w
	m.syncCount++
	return nil
}
func (m *memStore) ListPublicWorks(_ context.Context, q api.PublicListQuery) ([]api.VisualWork, int64, error) {
	m.lastPublic = q
	var out []api.VisualWork
	for _, w := range m.works {
		if w.Status != api.StatusPublished || w.Visibility != api.VisibilityPublic {
			continue
		}
		if q.YouthOnly && w.SensitivityRating == api.SensitivitySensitiveMask {
			continue
		}
		if q.ExcludeAIGC && w.AIGCDeclaration != api.AIGCNone {
			continue
		}
		if q.AIGCOnly && w.AIGCDeclaration == api.AIGCNone {
			continue
		}
		out = append(out, w)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ListAuthorWorks(context.Context, api.AuthorListQuery) ([]api.VisualWork, int64, error) {
	return nil, 0, nil
}
func (m *memStore) ListAdminWorks(context.Context, api.AdminListQuery) ([]api.VisualWork, int64, error) {
	var out []api.VisualWork
	for _, w := range m.works {
		out = append(out, w)
	}
	return out, int64(len(out)), nil
}
func (m *memStore) ApproveWork(_ context.Context, in api.ApproveInput) (api.VisualWork, error) {
	w, ok := m.works[in.WorkID]
	if !ok {
		return api.VisualWork{}, api.ErrNotFound
	}
	if w.Status == api.StatusPublished {
		return api.VisualWork{}, api.ErrInvalidState
	}
	w.Status = api.StatusPublished
	m.works[in.WorkID] = w
	return w, nil
}
func (m *memStore) RejectWork(_ context.Context, in api.RejectInput) (api.VisualWork, error) {
	w, ok := m.works[in.WorkID]
	if !ok {
		return api.VisualWork{}, api.ErrNotFound
	}
	if w.Status == api.StatusRejected {
		return api.VisualWork{}, api.ErrInvalidState
	}
	w.Status = api.StatusRejected
	w.RejectReason = in.Reason
	m.works[in.WorkID] = w
	return w, nil
}
func (m *memStore) ModerationRemoveWork(context.Context, string, string, int64) error { return nil }
func (m *memStore) ModerationRestoreWork(context.Context, string, int64) error        { return nil }
func (m *memStore) CreateSeries(_ context.Context, in api.CreateSeriesInput) (api.MangaSeries, error) {
	id := m.nextID("series")
	s := api.MangaSeries{SeriesID: id, AuthorAccountID: in.AuthorAccountID, AuthorUID: in.AuthorUID, Title: in.Title, ReadingDirection: in.ReadingDirection, Status: in.Status, SensitivityRating: in.SensitivityRating, AIGCDeclaration: in.AIGCDeclaration, TagIDs: in.TagIDs}
	m.series[id] = s
	return s, nil
}
func (m *memStore) GetSeries(_ context.Context, id string) (api.MangaSeries, error) {
	s, ok := m.series[id]
	if !ok {
		return api.MangaSeries{}, api.ErrSeriesNotFound
	}
	return s, nil
}
func (m *memStore) ListSeries(context.Context, api.ListSeriesQuery) ([]api.MangaSeries, int64, error) {
	return nil, 0, nil
}
func (m *memStore) UpdateSeries(context.Context, api.UpdateSeriesInput) (api.MangaSeries, error) {
	return api.MangaSeries{}, nil
}
func (m *memStore) DeleteSeries(context.Context, string, string, int64) error { return nil }
func (m *memStore) ListSeriesChapters(context.Context, string, bool, bool) ([]api.ChapterRef, error) {
	return []api.ChapterRef{}, nil
}
func (m *memStore) GetChapterNavigation(_ context.Context, workID string, _ bool) (api.NavigationResult, error) {
	w, ok := m.works[workID]
	if !ok {
		return api.NavigationResult{}, api.ErrNotFound
	}
	return api.NavigationResult{
		CurrentChapter: api.ChapterRef{WorkID: w.WorkID, Title: w.Title, VolumeNumber: w.VolumeNumber, ChapterNumber: w.ChapterNumber},
		TotalChapters:  1,
	}, nil
}
func (m *memStore) ListSpaceWorks(context.Context, api.SpaceListQuery) ([]api.VisualWork, bool, error) {
	return nil, false, nil
}
func (m *memStore) CountSpaceWorks(context.Context, api.SpaceListQuery) (int64, error) { return 0, nil }
func (m *memStore) ListFeedWorks(context.Context, content.FeedQuery) ([]api.VisualWork, bool, error) {
	return nil, false, nil
}
func (m *memStore) SearchLocalWorks(context.Context, content.SearchFallbackQuery) ([]api.VisualWork, error) {
	return nil, nil
}
func (m *memStore) ListWorksByTagIDs(context.Context, content.TagContentQuery) ([]api.VisualWork, bool, error) {
	return nil, false, nil
}
func (m *memStore) CountWorksByTagIDs(context.Context, []int64) (int64, error) { return 0, nil }
func (m *memStore) ExportAccountData(context.Context, string) (api.ExportBundle, error) {
	return api.ExportBundle{}, nil
}
func (m *memStore) CleanupAccountData(context.Context, string) error { return nil }

func TestHTTPHandlersUploadCreateHydrationDownloadYouthAndModeration(t *testing.T) {
	st := newMemStore()
	guard := &fakeGuard{principal: &access.Principal{AccountID: "author-1", UID: 1001}}
	uploader := &fakePurposeUpload{}
	proc := &fakeProcessing{}
	meta := fakeAssetMeta{}
	obj := &fakeObjectStore{}
	topics := &fakeTopics{}
	aud := &fakeAudit{}
	rtCfg := fakeRuntimeCfg{
		"visualworks": []byte(`{"enabled":true,"maxOriginalFileBytes":10485760,"defaultStripGps":true,"paletteMaxColors":4,"downloadUrlTTLSeconds":180,"requireModerationForSensitive":true}`),
	}

	h := Handlers{
		Store:         st,
		Guard:         guard,
		Responder:     stubResponder{},
		PurposeUpload: uploader,
		AssetMeta:     meta,
		Processing:    proc,
		Objects:       obj,
		Entitlements:  fakeEntitlements{"sponsor-1:sponsors_only": true, "buyer-1:paid": true},
		Tags:          fakeTags{canonMap: map[int64]int64{99: 10}, expandMap: map[int64][]int64{10: {10, 11}}},
		Topics:        topics,
		Privacy: fakePrivacy{
			"author-1": {
				DefaultOriginalImageDownload: "followers",
				DefaultWatermarkEnabled:      true,
				WatermarkText:                "@author1",
				DisallowSearchIndexing:       true,
				DisallowAICrawling:           true,
			},
		},
		Following:     fakeFollowing{{"follower-1", "author-1"}: true},
		ContentFilter: fakeContentFilter{rejectWord: "FORBIDDEN_WORD"},
		RuntimeCfg:    rtCfg,
		Audit:         aud,
		Clock:         fakeClock{now: time.UnixMilli(1700000000000)},
	}

	routes := fakeRoutes{}
	if err := h.Register(routes); err != nil {
		t.Fatalf("Register routes failed: %v", err)
	}
	if len(routes) != 18 {
		t.Fatalf("expected 18 registered routes, got %d", len(routes))
	}

	// 1. Upload session enforces runtimecfg maxOriginalFileBytes (10MB).
	reqTooBig := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works/upload-sessions",
		bytes.NewBufferString(`{"purpose":"photo-original","contentType":"image/jpeg","fileSizeBytes":20000000}`))
	rec := httptest.NewRecorder()
	routes["POST /api/v1/visual-works/upload-sessions"].Handle.ServeHTTP(rec, reqTooBig)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for file exceeding maxOriginalFileBytes, got %d %s", rec.Code, rec.Body.String())
	}

	reqUpload := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works/upload-sessions",
		bytes.NewBufferString(`{"purpose":"photo-original","contentType":"image/jpeg","fileSizeBytes":2048000}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/upload-sessions"].Handle.ServeHTTP(rec, reqUpload)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 upload session, got %d %s", rec.Code, rec.Body.String())
	}

	// 2. Create photo work -> enqueues image processing with StripGPS, PaletteMaxColors, ScrubOriginalEXIF, author watermark; canonicalizes tag 99 -> 10; links topics.
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works", bytes.NewBufferString(`{
		"kind":"photo",
		"title":"Mountain Dawn",
		"pages":[{"assetKey":"photo-original-author-1-asset1.png"}],
		"tagIds":[99],
		"topics":["Landscape"],
		"downloadPolicy":"inherit_profile",
		"scrubOriginalExif":true
	}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works"].Handle.ServeHTTP(rec, reqCreate)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create work, got %d %s", rec.Code, rec.Body.String())
	}
	var createEnv struct {
		Data VisualWorkDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createEnv)
	workID := createEnv.Data.WorkID
	pageID := createEnv.Data.Pages[0].PageID
	if len(createEnv.Data.TagIDs) != 1 || createEnv.Data.TagIDs[0] != 10 {
		t.Fatalf("expected canonicalized tagIds [10], got %v", createEnv.Data.TagIDs)
	}
	if len(proc.jobs) != 1 || !proc.jobs[0].ExtractEXIF || !proc.jobs[0].StripGPS || proc.jobs[0].PaletteMaxColors != 4 ||
		!proc.jobs[0].ScrubOriginalEXIF || !proc.jobs[0].WatermarkEnabled || proc.jobs[0].WatermarkText != "@author1" {
		t.Fatalf("unexpected EnqueueImageProcess payload: %+v", proc.jobs)
	}
	if len(topics.linked) != 1 {
		t.Fatalf("expected topic link call, got %v", topics.linked)
	}

	// 3. Original download gate:
	// 3a. Stranger denied (inherit_profile -> followers)
	guard.principal = &access.Principal{AccountID: "stranger-1", UID: 2001}
	dlReq := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works/"+workID+"/pages/"+pageID+"/original-download", nil)
	dlReq.SetPathValue("workId", workID)
	dlReq.SetPathValue("pageId", pageID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, dlReq)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "visualworks.download_followers_only") {
		t.Fatalf("expected 403 download_followers_only for stranger, got %d %s", rec.Code, rec.Body.String())
	}

	// 3b. Follower allowed by policy, BUT scrubOriginalExif=true and scrubbedKey not ready -> 409 visualworks.scrub_pending!
	guard.principal = &access.Principal{AccountID: "follower-1", UID: 2002}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, dlReq)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "visualworks.scrub_pending") {
		t.Fatalf("expected 409 visualworks.scrub_pending when scrub not ready, got %d %s", rec.Code, rec.Body.String())
	}

	// 3c. Simulate async media-worker completing EXIF + palette + scrubbedKey in assets.metadata@1!
	meta["photo-original-author-1-asset1.png"] = store.AssetExtendedMetadata{
		AssetKey:       "photo-original-author-1-asset1.png",
		Width:          6000,
		Height:         4000,
		Status:         "ready",
		EXIF:           &store.AssetEXIF{Make: "Fujifilm", Model: "X-T5", ISO: 160, GPSScrubbed: true},
		DominantColors: []string{"#224466", "#aa8844"},
		EXIFScrubbed:   true,
		ScrubbedKey:    "scrubbed/photo-1.png",
	}

	// GET detail triggers lazy hydration + sync back to store + X-Robots-Tag headers!
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/visual-works/"+workID, nil)
	getReq.SetPathValue("workId", workID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/visual-works/{workId}"].Handle.ServeHTTP(rec, getReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 detail, got %d %s", rec.Code, rec.Body.String())
	}
	if xrt := rec.Header().Get("X-Robots-Tag"); !strings.Contains(xrt, "noindex") || !strings.Contains(xrt, "noai") {
		t.Fatalf("expected X-Robots-Tag honoring author indexing & AI crawling privacy, got %q", xrt)
	}
	var detailEnv struct {
		Data VisualWorkDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &detailEnv)
	if detailEnv.Data.Pages[0].EXIF == nil || detailEnv.Data.Pages[0].EXIF.CameraModel != "X-T5" ||
		detailEnv.Data.PrimaryColorHex != "#224466" || st.syncCount == 0 {
		t.Fatalf("expected hydrated EXIF/palette and sync writeback, got %+v syncCount=%d", detailEnv.Data, st.syncCount)
	}

	// 3d. Now follower download succeeds and selects scrubbedKey with 180s TTL + attachment Content-Disposition + Cache-Control: no-store!
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, dlReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 download after scrub ready, got %d %s", rec.Code, rec.Body.String())
	}
	if obj.lastPresign.Key != "scrubbed/photo-1.png" || obj.lastPresign.Expires != 180*time.Second ||
		!strings.HasPrefix(obj.lastPresign.ContentDisposition, "attachment; filename=") {
		t.Fatalf("unexpected presign input: %+v", obj.lastPresign)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on download response")
	}

	// 4. RequireModerationForSensitive routes sensitive_mask to pending -> admin approve -> youth mode blocks detail with 403!
	guard.principal = &access.Principal{AccountID: "author-1", UID: 1001}
	sensReq := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works", bytes.NewBufferString(`{
		"kind":"illustration",
		"title":"Sensitive Sketch",
		"pages":[{"assetKey":"ill-1.png"}],
		"sensitivityRating":"sensitive_mask",
		"aigcDeclaration":"generated"
	}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works"].Handle.ServeHTTP(rec, sensReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 pending sensitive work, got %d %s", rec.Code, rec.Body.String())
	}
	var sensEnv struct {
		Data VisualWorkDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sensEnv)
	if sensEnv.Data.Status != api.StatusPending {
		t.Fatalf("expected pending status when requireModerationForSensitive=true, got %q", sensEnv.Data.Status)
	}

	// Admin approves sensitive work.
	guard.principal = &access.Principal{AccountID: "mod-1", UID: 1}
	appReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/visual-works/"+sensEnv.Data.WorkID+"/approve", bytes.NewBufferString(`{}`))
	appReq.SetPathValue("workId", sensEnv.Data.WorkID)
	rec = httptest.NewRecorder()
	routes["POST /api/v1/admin/visual-works/{workId}/approve"].Handle.ServeHTTP(rec, appReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 admin approve, got %d %s", rec.Code, rec.Body.String())
	}

	// Youth mode viewer gets 403 visualworks.youth_mode_restricted on sensitive_mask detail!
	guard.principal = &access.Principal{AccountID: "youth-1", UID: 3001, YouthMode: true}
	sensGet := httptest.NewRequest(http.MethodGet, "/api/v1/visual-works/"+sensEnv.Data.WorkID, nil)
	sensGet.SetPathValue("workId", sensEnv.Data.WorkID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/visual-works/{workId}"].Handle.ServeHTTP(rec, sensGet)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "visualworks.youth_mode_restricted") {
		t.Fatalf("expected 403 visualworks.youth_mode_restricted, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Public list query expands tagIds via tags.resolve@1 and rejects conflicting excludeAigc+aigcOnly.
	badList := httptest.NewRequest(http.MethodGet, "/api/v1/visual-works?excludeAigc=true&aigcOnly=true", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/visual-works"].Handle.ServeHTTP(rec, badList)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on conflicting excludeAigc+aigcOnly, got %d", rec.Code)
	}

	goodList := httptest.NewRequest(http.MethodGet, "/api/v1/visual-works?tagIds=10&excludeAigc=true", nil)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/visual-works"].Handle.ServeHTTP(rec, goodList)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 list, got %d %s", rec.Code, rec.Body.String())
	}
	if len(st.lastPublic.TagIDs) != 2 || !st.lastPublic.ExcludeAIGC || !st.lastPublic.YouthOnly {
		t.Fatalf("expected expanded tagIds [10,11], ExcludeAIGC=true, YouthOnly=true; got %+v", st.lastPublic)
	}

	// 6. ContentFilter rejection returns 422 visualworks.content_rejected.
	guard.principal = &access.Principal{AccountID: "author-1", UID: 1001}
	rejReq := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works", bytes.NewBufferString(`{
		"kind":"illustration",
		"title":"Contains FORBIDDEN_WORD",
		"pages":[{"assetKey":"ok.png"}]
	}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works"].Handle.ServeHTTP(rec, rejReq)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "visualworks.content_rejected") {
		t.Fatalf("expected 422 visualworks.content_rejected, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. Manga series CRUD + directory + navigation HTTP flow.
	serReq := httptest.NewRequest(http.MethodPost, "/api/v1/manga-series", bytes.NewBufferString(`{
		"title":"Moonlit Blade",
		"summary":"Samurai fantasy",
		"readingDirection":"rtl",
		"status":"ongoing"
	}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/manga-series"].Handle.ServeHTTP(rec, serReq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create series, got %d %s", rec.Code, rec.Body.String())
	}
	var serEnv struct {
		Data MangaSeriesDTO `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &serEnv)
	dirReq := httptest.NewRequest(http.MethodGet, "/api/v1/manga-series/"+serEnv.Data.SeriesID+"/directory", nil)
	dirReq.SetPathValue("seriesId", serEnv.Data.SeriesID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/manga-series/{seriesId}/directory"].Handle.ServeHTTP(rec, dirReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 series directory, got %d %s", rec.Code, rec.Body.String())
	}
	navReq := httptest.NewRequest(http.MethodGet, "/api/v1/visual-works/"+workID+"/navigation", nil)
	navReq.SetPathValue("workId", workID)
	rec = httptest.NewRecorder()
	routes["GET /api/v1/visual-works/{workId}/navigation"].Handle.ServeHTTP(rec, navReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 work navigation, got %d %s", rec.Code, rec.Body.String())
	}

	// 8. Sponsor & paid download gates + fail-closed when commerce.entitlements@1 is missing + owner bypass on deny.
	spWork, _ := st.CreateWork(t.Context(), api.CreateWorkInput{
		AuthorAccountID: "author-1",
		AuthorUID:       1001,
		Kind:            api.KindIllustration,
		Title:           "Sponsor Art",
		Pages:           []api.WorkPage{{AssetKey: "sponsor-art.png"}},
		Visibility:      api.VisibilityPublic,
		DownloadPolicy:  api.DownloadPolicySponsors,
		Status:          api.StatusPublished,
	})
	spDL := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works/"+spWork.WorkID+"/pages/"+spWork.Pages[0].PageID+"/original-download", nil)
	spDL.SetPathValue("workId", spWork.WorkID)
	spDL.SetPathValue("pageId", spWork.Pages[0].PageID)

	guard.principal = &access.Principal{AccountID: "sponsor-1", UID: 4001}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, spDL)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 download for entitled sponsor, got %d %s", rec.Code, rec.Body.String())
	}

	// Same sponsor rejected fail-closed if Entitlements evaluator is not wired!
	hNoEnt := h
	hNoEnt.Entitlements = nil
	routesNoEnt := fakeRoutes{}
	_ = hNoEnt.Register(routesNoEnt)
	rec = httptest.NewRecorder()
	routesNoEnt["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, spDL)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "visualworks.download_entitlement_required") {
		t.Fatalf("expected fail-closed 403 download_entitlement_required when entitlements nil, got %d %s", rec.Code, rec.Body.String())
	}

	// Deny policy rejects stranger, allows owner bypass.
	denyWork, _ := st.CreateWork(t.Context(), api.CreateWorkInput{
		AuthorAccountID: "author-1",
		AuthorUID:       1001,
		Kind:            api.KindIllustration,
		Title:           "No Download Art",
		Pages:           []api.WorkPage{{AssetKey: "nodl.png"}},
		Visibility:      api.VisibilityPublic,
		DownloadPolicy:  api.DownloadPolicyDeny,
		Status:          api.StatusPublished,
	})
	denyDL := httptest.NewRequest(http.MethodPost, "/api/v1/visual-works/"+denyWork.WorkID+"/pages/"+denyWork.Pages[0].PageID+"/original-download", nil)
	denyDL.SetPathValue("workId", denyWork.WorkID)
	denyDL.SetPathValue("pageId", denyWork.Pages[0].PageID)

	guard.principal = &access.Principal{AccountID: "stranger-1", UID: 2001}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, denyDL)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "visualworks.download_forbidden") {
		t.Fatalf("expected 403 download_forbidden for stranger on deny policy, got %d %s", rec.Code, rec.Body.String())
	}
	guard.principal = &access.Principal{AccountID: "author-1", UID: 1001}
	rec = httptest.NewRecorder()
	routes["POST /api/v1/visual-works/{workId}/pages/{pageId}/original-download"].Handle.ServeHTTP(rec, denyDL)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected owner bypass 200 on deny policy, got %d %s", rec.Code, rec.Body.String())
	}
}
