package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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

type fakeCoverSigner struct {
	lastOwner   string
	lastPurpose string
	lastCT      string
	lastMax     int64
	err         error
}

func (f *fakeCoverSigner) SignDirectUpload(_ context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error) {
	f.lastOwner = owner
	f.lastPurpose = purpose
	f.lastCT = contentType
	f.lastMax = maxBytes
	if f.err != nil {
		return DirectUploadGrant{}, f.err
	}
	return DirectUploadGrant{
		AssetKey:  "favorite-cover-key-1",
		UploadURL: "https://uploads.example/favorite-cover-key-1",
		Method:    "PUT",
		Headers:   map[string]string{"Content-Type": contentType},
		ExpiresAt: 1700000660000,
	}, nil
}

type fakeRepo struct {
	folders       []api.Folder
	items         map[int64][]api.FavoriteItem
	subs          map[int64]map[string]int64
	collaborators map[int64]map[int64]api.Collaborator
	logs          map[int64][]api.ActivityLog
	maxItems      int
	err           error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		items:         map[int64][]api.FavoriteItem{},
		subs:          map[int64]map[string]int64{},
		collaborators: map[int64]map[int64]api.Collaborator{},
		logs:          map[int64][]api.ActivityLog{},
		maxItems:      100,
	}
}

func (f *fakeRepo) Create(_ context.Context, in api.CreateFolderInput) (api.Folder, error) {
	if f.err != nil {
		return api.Folder{}, f.err
	}
	if in.Cover == "foreign-cover" {
		return api.Folder{}, api.ErrAssetOwnershipMismatch
	}
	row := api.Folder{
		FavoriteID:     int64(len(f.folders) + 1),
		OwnerAccountID: in.OwnerAccountID,
		OwnerUID:       in.OwnerUID,
		Title:          in.Title,
		Description:    in.Description,
		Cover:          in.Cover,
		Visibility:     in.Visibility,
		CreatedAt:      in.Now,
		UpdatedAt:      in.Now,
	}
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
	if in.Cover != nil {
		row.Cover = *in.Cover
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

func (f *fakeRepo) AddItem(_ context.Context, in api.UpsertItemInput) (api.FavoriteItem, error) {
	if in.FavoriteID == 404 {
		return api.FavoriteItem{}, api.ErrNotFound
	}
	list := f.items[in.FavoriteID]
	for i := range list {
		if list[i].TargetType == in.TargetType && list[i].TargetRef == in.TargetRef {
			if in.Title != nil {
				list[i].Title = *in.Title
			}
			if in.Note != nil {
				list[i].Note = *in.Note
			}
			if in.SortWeight != nil {
				list[i].SortWeight = *in.SortWeight
			}
			list[i].UpdatedAt = in.Now
			f.items[in.FavoriteID] = list
			return list[i], nil
		}
	}
	if len(list) >= f.maxItems {
		return api.FavoriteItem{}, api.ErrFolderFull
	}
	it := api.FavoriteItem{
		FavoriteID:       in.FavoriteID,
		TargetType:       in.TargetType,
		TargetRef:        in.TargetRef,
		AddedByAccountID: in.ActorAccountID,
		AddedAt:          in.Now,
		UpdatedAt:        in.Now,
		Available:        true,
	}
	if in.Title != nil {
		it.Title = *in.Title
	}
	if in.Note != nil {
		it.Note = *in.Note
	}
	if in.SortWeight != nil {
		it.SortWeight = *in.SortWeight
	}
	f.items[in.FavoriteID] = append(list, it)
	f.logs[in.FavoriteID] = append(f.logs[in.FavoriteID], api.ActivityLog{
		LogID:      "log-add",
		FavoriteID: in.FavoriteID,
		ActorUID:   in.ActorUID,
		Action:     api.ActionAddItem,
		TargetType: in.TargetType,
		TargetRef:  in.TargetRef,
		CreatedAt:  in.Now,
	})
	return it, nil
}

func (f *fakeRepo) RemoveItem(_ context.Context, _ string, actorUID, favoriteID int64, targetType, targetRef string, now int64) error {
	list := f.items[favoriteID]
	f.items[favoriteID] = slices.DeleteFunc(list, func(it api.FavoriteItem) bool {
		return it.TargetType == targetType && it.TargetRef == targetRef
	})
	f.logs[favoriteID] = append(f.logs[favoriteID], api.ActivityLog{
		LogID:      "log-rem",
		FavoriteID: favoriteID,
		ActorUID:   actorUID,
		Action:     api.ActionRemoveItem,
		TargetType: targetType,
		TargetRef:  targetRef,
		CreatedAt:  now,
	})
	return nil
}

func (f *fakeRepo) ListItems(_ context.Context, q api.ListItemsQuery) ([]api.FavoriteItem, int64, error) {
	var filtered []api.FavoriteItem
	for _, it := range f.items[q.FavoriteID] {
		if q.TargetType != "" && it.TargetType != q.TargetType {
			continue
		}
		if q.Query != "" && !strings.Contains(strings.ToLower(it.Title+" "+it.Note), strings.ToLower(q.Query)) {
			continue
		}
		filtered = append(filtered, it)
	}
	if q.Sort == api.SortCustom {
		slices.SortFunc(filtered, func(a, b api.FavoriteItem) int {
			if a.SortWeight != b.SortWeight {
				if a.SortWeight < b.SortWeight {
					return -1
				}
				return 1
			}
			return 0
		})
	}
	return filtered, int64(len(filtered)), nil
}

func (f *fakeRepo) ReorderItems(_ context.Context, _ string, _ int64, favoriteID int64, items []api.ReorderItemInput, _ int64) (int, error) {
	list := f.items[favoriteID]
	updated := 0
	for _, req := range items {
		for i := range list {
			if list[i].TargetType == req.TargetType && list[i].TargetRef == req.TargetRef {
				list[i].SortWeight = req.SortWeight
				updated++
			}
		}
	}
	f.items[favoriteID] = list
	return updated, nil
}

func (f *fakeRepo) BatchTransfer(_ context.Context, in api.BatchTransferInput) (api.BatchTransferSummary, error) {
	if in.TargetFavoriteID == 999 {
		return api.BatchTransferSummary{}, api.ErrFolderFull
	}
	if in.SourceFavoriteID == 99 {
		return api.BatchTransferSummary{}, api.ErrForbidden
	}
	src := f.items[in.SourceFavoriteID]
	transferred := 0
	for _, ref := range in.Items {
		for _, it := range src {
			if it.TargetType == ref.TargetType && it.TargetRef == ref.TargetRef {
				copied := it
				copied.FavoriteID = in.TargetFavoriteID
				f.items[in.TargetFavoriteID] = append(f.items[in.TargetFavoriteID], copied)
				transferred++
			}
		}
	}
	if in.Mode == api.TransferModeMove {
		f.items[in.SourceFavoriteID] = slices.DeleteFunc(src, func(it api.FavoriteItem) bool {
			for _, ref := range in.Items {
				if it.TargetType == ref.TargetType && it.TargetRef == ref.TargetRef {
					return true
				}
			}
			return false
		})
	}
	return api.BatchTransferSummary{
		Mode:             in.Mode,
		SourceFavoriteID: in.SourceFavoriteID,
		TargetFavoriteID: in.TargetFavoriteID,
		TransferredCount: transferred,
		SkippedCount:     len(in.Items) - transferred,
	}, nil
}

func (f *fakeRepo) GetFolderDetail(_ context.Context, viewerAccountID string, favoriteID int64) (api.FolderDetail, error) {
	if favoriteID == 403 {
		return api.FolderDetail{}, api.ErrPrivacyRestricted
	}
	for _, folder := range f.folders {
		if folder.FavoriteID == favoriteID {
			items := f.items[favoriteID]
			role := ""
			if folder.OwnerAccountID == viewerAccountID {
				role = api.RoleOwner
			}
			_, sub := f.subs[favoriteID][viewerAccountID]
			return api.FolderDetail{
				Folder:       folder,
				ItemCount:    int64(len(items)),
				ViewerRole:   role,
				Subscribed:   sub,
				ItemsPreview: items,
			}, nil
		}
	}
	return api.FolderDetail{}, api.ErrNotFound
}

func (f *fakeRepo) Subscribe(_ context.Context, subscriberAccountID string, _, favoriteID, now int64) (api.Folder, bool, error) {
	if favoriteID == 100 {
		return api.Folder{}, false, api.ErrSelfOperation
	}
	for i := range f.folders {
		if f.folders[i].FavoriteID == favoriteID {
			if f.subs[favoriteID] == nil {
				f.subs[favoriteID] = map[string]int64{}
			}
			if _, exists := f.subs[favoriteID][subscriberAccountID]; !exists {
				f.subs[favoriteID][subscriberAccountID] = now
				f.folders[i].SubscriberCount++
				return f.folders[i], true, nil
			}
			return f.folders[i], false, nil
		}
	}
	return api.Folder{}, false, api.ErrNotFound
}

func (f *fakeRepo) Unsubscribe(_ context.Context, subscriberAccountID string, favoriteID int64) error {
	if m := f.subs[favoriteID]; m != nil {
		delete(m, subscriberAccountID)
	}
	return nil
}

func (f *fakeRepo) ListSubscriptions(_ context.Context, subscriberAccountID string, _, _ int) ([]api.FolderSubscription, int64, error) {
	var out []api.FolderSubscription
	for _, folder := range f.folders {
		if ts, ok := f.subs[folder.FavoriteID][subscriberAccountID]; ok {
			out = append(out, api.FolderSubscription{Folder: folder, SubscribedAt: ts})
		}
	}
	return out, int64(len(out)), nil
}

func (f *fakeRepo) ListCollaborators(_ context.Context, _ string, favoriteID int64) ([]api.Collaborator, error) {
	var out []api.Collaborator
	for _, c := range f.collaborators[favoriteID] {
		out = append(out, c)
	}
	return out, nil
}

func (f *fakeRepo) UpsertCollaborator(_ context.Context, ownerAccountID string, _, favoriteID, targetUID int64, role string, now int64) (api.Collaborator, error) {
	if targetUID == 404 {
		return api.Collaborator{}, api.ErrTargetNotFound
	}
	if f.collaborators[favoriteID] == nil {
		f.collaborators[favoriteID] = map[int64]api.Collaborator{}
	}
	c := api.Collaborator{
		FavoriteID:            favoriteID,
		CollaboratorAccountID: "collab-acct",
		CollaboratorUID:       targetUID,
		Role:                  role,
		AddedByAccountID:      ownerAccountID,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	f.collaborators[favoriteID][targetUID] = c
	return c, nil
}

func (f *fakeRepo) RemoveCollaborator(_ context.Context, _ string, _, favoriteID, targetUID, _ int64) error {
	delete(f.collaborators[favoriteID], targetUID)
	return nil
}

func (f *fakeRepo) ListActivityLogs(_ context.Context, _ string, favoriteID int64, _, _ int) ([]api.ActivityLog, int64, error) {
	logs := f.logs[favoriteID]
	return logs, int64(len(logs)), nil
}

func TestFavoritesModernRESTAndI18n(t *testing.T) {
	repo := newFakeRepo()
	routes := fakeRoutes{}
	h := Handlers{
		Store:     repo,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 24 {
		t.Fatalf("expected 24 favorites routes, got %d", len(routes))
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

func TestFavoritesPolymorphicCoverTransferSubscribeAndCollab(t *testing.T) {
	repo := newFakeRepo()
	signer := &fakeCoverSigner{}
	routes := fakeRoutes{}
	h := Handlers{
		Store:         repo,
		Guard:         fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:     stubResponder{},
		PurposeUpload: signer,
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Cover upload session signs purpose "favorite-cover"
	rec := httptest.NewRecorder()
	routes["POST /api/v1/favorites/cover-upload-sessions"].ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/v1/favorites/cover-upload-sessions", strings.NewReader(`{"contentType":"image/webp"}`)),
	)
	if rec.Code != http.StatusCreated || signer.lastPurpose != "favorite-cover" || signer.lastCT != "image/webp" {
		t.Fatalf("cover session failed: code=%d purpose=%q ct=%q body=%s", rec.Code, signer.lastPurpose, signer.lastCT, rec.Body.String())
	}

	// Foreign cover rejected with 403
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/favorites"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites", strings.NewReader(`{"title":"Mine","cover":"foreign-cover"}`)))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"favorites.asset_ownership_mismatch"`) {
		t.Fatalf("expected 403 asset mismatch, got %d %s", rec.Code, rec.Body.String())
	}

	// Create 2 folders (id=1, id=2)
	for _, title := range []string{"Playlist A", "Playlist B"} {
		rec = httptest.NewRecorder()
		routes["POST /api/v1/me/favorites"].ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites", strings.NewReader(`{"title":"`+title+`","visibility":"public"}`)))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create folder %s: %d %s", title, rec.Code, rec.Body.String())
		}
	}

	// 2. Add polymorphic items across genres
	for idx, tc := range []struct {
		typ, ref, body string
	}{
		{"video", "vid-1", `{"title":"Go Concurrency","note":"great talk","sortWeight":20}`},
		{"article", "art-1", `{"title":"Architecture Guide","note":"must read","sortWeight":10}`},
		{"podcast", "pod-1", `{"title":"Systems Show","note":"episode 9","sortWeight":30}`},
		{"illustration", "ill-1", `{}`},
		{"moment", "mom-1", `{}`},
		{"post", "post-1", `{}`},
		{"answer", "ans-1", `{}`},
	} {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/me/favorites/1/items/"+tc.typ+"/"+tc.ref, strings.NewReader(tc.body))
		req.SetPathValue("favoriteId", "1")
		req.SetPathValue("targetType", tc.typ)
		req.SetPathValue("targetRef", tc.ref)
		rec = httptest.NewRecorder()
		routes["PUT /api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}"].ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"targetType":"`+tc.typ+`"`) {
			t.Fatalf("item #%d (%s): code=%d body=%s", idx, tc.typ, rec.Code, rec.Body.String())
		}
	}

	// Reject unsupported targetType with ja locale
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/favorites/1/items/unknown/x", strings.NewReader(`{}`))
	req.SetPathValue("favoriteId", "1")
	req.SetPathValue("targetType", "unknown")
	req.SetPathValue("targetRef", "x")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"ja"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/favorites/{favoriteId}/items/{targetType}/{targetRef}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "ja" {
		t.Fatalf("expected 422 ja, got %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. List with ?q= search and ?sort=custom
	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/favorites/1/items?q=Architecture&sort=custom", nil)
	req.SetPathValue("favoriteId", "1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/favorites/{favoriteId}/items"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"art-1"`) || strings.Contains(rec.Body.String(), `"vid-1"`) {
		t.Fatalf("search failed: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Reorder items
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/me/favorites/1/items/reorder", strings.NewReader(`{"items":[{"targetType":"podcast","targetRef":"pod-1"},{"targetType":"video","targetRef":"vid-1"}]}`))
	req.SetPathValue("favoriteId", "1")
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/favorites/{favoriteId}/items/reorder"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"updatedCount":2`) {
		t.Fatalf("reorder failed: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Batch transfer move & folder-full 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites/items/batch-transfer", strings.NewReader(`{"mode":"move","sourceFavoriteId":1,"targetFavoriteId":2,"items":[{"targetType":"article","targetRef":"art-1"}]}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/favorites/items/batch-transfer"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"transferredCount":1`) {
		t.Fatalf("batch transfer failed: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodPost, "/api/v1/me/favorites/items/batch-transfer", strings.NewReader(`{"mode":"copy","sourceFavoriteId":1,"targetFavoriteId":999,"items":[{"targetType":"video","targetRef":"vid-1"}]}`))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/me/favorites/items/batch-transfer"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"favorites.folder_full"`) {
		t.Fatalf("expected 409 folder_full, got %d %s", rec.Code, rec.Body.String())
	}

	// 6. Public detail, subscribe, list subscriptions, unsubscribe
	req = httptest.NewRequest(http.MethodGet, "/api/v1/favorites/2", nil)
	req.SetPathValue("favoriteId", "2")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/favorites/{favoriteId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"itemsPreview"`) || !strings.Contains(rec.Body.String(), `"art-1"`) {
		t.Fatalf("folder detail failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/favorites/2/subscribe", nil)
	req.SetPathValue("favoriteId", "2")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/favorites/{favoriteId}/subscribe"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"subscribed":true`) || !strings.Contains(rec.Body.String(), `"subscriberCount":1`) {
		t.Fatalf("subscribe failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/favorite-subscriptions"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/favorite-subscriptions", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"Playlist B"`) {
		t.Fatalf("list subscriptions failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/favorites/2/subscribe", nil)
	req.SetPathValue("favoriteId", "2")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/favorites/{favoriteId}/subscribe"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("unsubscribe failed: %d", rec.Code)
	}

	// 7. Collaborators & activity logs
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/favorites/1/collaborators/42", strings.NewReader(`{"role":"editor"}`))
	req.SetPathValue("favoriteId", "1")
	req.SetPathValue("uid", "42")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/favorites/{favoriteId}/collaborators/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"role":"editor"`) {
		t.Fatalf("upsert collaborator failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/favorites/1/collaborators/42", strings.NewReader(`{"role":"admin"}`))
	req.SetPathValue("favoriteId", "1")
	req.SetPathValue("uid", "42")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/favorites/{favoriteId}/collaborators/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"favorites.invalid_role"`) {
		t.Fatalf("expected 422 invalid_role, got %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/favorites/1/collaborators", nil)
	req.SetPathValue("favoriteId", "1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/favorites/{favoriteId}/collaborators"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"collaboratorUid":42`) {
		t.Fatalf("list collaborators failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/favorites/1/collaborators/42", nil)
	req.SetPathValue("favoriteId", "1")
	req.SetPathValue("uid", "42")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/favorites/{favoriteId}/collaborators/{uid}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove collaborator failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/favorites/1/activity-logs", nil)
	req.SetPathValue("favoriteId", "1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/favorites/{favoriteId}/activity-logs"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"add_item"`) {
		t.Fatalf("activity logs failed: %d %s", rec.Code, rec.Body.String())
	}
}
