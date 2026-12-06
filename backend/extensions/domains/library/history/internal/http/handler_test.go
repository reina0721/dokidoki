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
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
)

type fakeRoutes map[string]http.Handler

func (f fakeRoutes) AddRoute(r transport.Route) error { f[r.ID] = r.Handle; return nil }

type fakeGuard struct{ p access.Principal }

func (g fakeGuard) RequireSession(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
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
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

type fakeHistory struct {
	lastUpsert api.UpsertInput
	entries    []api.Entry
}

func (f *fakeHistory) Upsert(_ context.Context, in api.UpsertInput) (api.Entry, error) {
	f.lastUpsert = in
	anchor := ""
	if in.Anchor != nil {
		anchor = *in.Anchor
	}
	e := api.Entry{AccountID: in.AccountID, UID: in.UID, TargetType: in.TargetType, TargetID: in.TargetID, Anchor: anchor, UpdatedAt: in.Now}
	f.entries = []api.Entry{e}
	return e, nil
}
func (f *fakeHistory) DeleteEntry(context.Context, string, string, string) error { return nil }
func (f *fakeHistory) ClearAll(context.Context, string) error                    { return nil }
func (f *fakeHistory) List(_ context.Context, _ api.ListQuery) ([]api.Entry, int64, error) {
	return f.entries, int64(len(f.entries)), nil
}

type fakeRuntimeCfg struct {
	raw []byte
}

func (f fakeRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != "library" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakePrefs struct {
	noHistory bool
}

func (f fakePrefs) PreferencesByAccountID(_ context.Context, _ string) (UserPreferences, bool, error) {
	return UserPreferences{NoViewHistory: f.noHistory}, true, nil
}

type fakeProgress struct {
	items map[string]api.PlaybackProgress
}

func (f *fakeProgress) SyncProgress(_ context.Context, in api.ProgressSyncInput) (api.PartProgress, bool, error) {
	if f.items == nil {
		f.items = map[string]api.PlaybackProgress{}
	}
	part := api.PartProgress{
		PartID:          in.PartID,
		PositionSeconds: in.PositionSeconds,
		DurationSeconds: in.DurationSeconds,
		Completed:       in.Completed,
		DeviceID:        in.DeviceID,
		ClientUpdatedAt: in.ClientUpdatedAt,
		UpdatedAt:       in.UpdatedAt,
	}
	f.items[in.VideoUUID] = api.PlaybackProgress{
		AccountID:  in.AccountID,
		UID:        in.UID,
		VideoUUID:  in.VideoUUID,
		VideoID:    in.VideoID,
		LastPartID: in.PartID,
		Parts:      map[string]api.PartProgress{in.PartID: part},
		UpdatedAt:  in.UpdatedAt,
	}
	return part, true, nil
}
func (f *fakeProgress) GetProgress(_ context.Context, _, videoUUID string) (api.PlaybackProgress, bool, error) {
	p, ok := f.items[videoUUID]
	return p, ok, nil
}
func (f *fakeProgress) ListProgress(_ context.Context, _ string, _, _ int) ([]api.PlaybackProgress, int64, error) {
	var out []api.PlaybackProgress
	for _, v := range f.items {
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

type fakeWatchLater struct {
	items []api.WatchLaterItem
	cap   int
}

func (f *fakeWatchLater) Enqueue(_ context.Context, in api.WatchLaterEnqueueInput) (api.WatchLaterItem, bool, error) {
	for i := range f.items {
		if f.items[i].AccountID == in.AccountID && f.items[i].TargetType == in.TargetType && f.items[i].TargetID == in.TargetID {
			if in.Title != nil {
				f.items[i].Title = *in.Title
			}
			f.items[i].UpdatedAt = in.Now
			return f.items[i], false, nil
		}
	}
	if f.cap > 0 && len(f.items) >= f.cap {
		return api.WatchLaterItem{}, false, api.ErrWatchLaterFull
	}
	var maxPos int64
	for _, it := range f.items {
		if it.Position > maxPos {
			maxPos = it.Position
		}
	}
	it := api.WatchLaterItem{
		AccountID:  in.AccountID,
		UID:        in.UID,
		TargetType: in.TargetType,
		TargetID:   in.TargetID,
		Position:   maxPos + 1,
		AddedAt:    in.Now,
		UpdatedAt:  in.Now,
	}
	if in.Title != nil {
		it.Title = *in.Title
	}
	f.items = append(f.items, it)
	return it, true, nil
}

func (f *fakeWatchLater) Remove(_ context.Context, accountID, targetType, targetID string) (bool, error) {
	before := len(f.items)
	f.items = slices.DeleteFunc(f.items, func(it api.WatchLaterItem) bool {
		return it.AccountID == accountID && it.TargetType == targetType && it.TargetID == targetID
	})
	return len(f.items) < before, nil
}

func (f *fakeWatchLater) Clear(_ context.Context, accountID string) error {
	f.items = slices.DeleteFunc(f.items, func(it api.WatchLaterItem) bool { return it.AccountID == accountID })
	return nil
}

func (f *fakeWatchLater) List(_ context.Context, q api.WatchLaterListQuery) ([]api.WatchLaterItem, int64, error) {
	var out []api.WatchLaterItem
	for _, it := range f.items {
		if it.AccountID != q.AccountID {
			continue
		}
		if q.TargetType != "" && it.TargetType != q.TargetType {
			continue
		}
		out = append(out, it)
	}
	if q.Sort == api.WatchLaterSortAddedAt {
		slices.SortFunc(out, func(a, b api.WatchLaterItem) int {
			if a.AddedAt > b.AddedAt {
				return -1
			}
			if a.AddedAt < b.AddedAt {
				return 1
			}
			return 0
		})
	} else {
		slices.SortFunc(out, func(a, b api.WatchLaterItem) int {
			if a.Position < b.Position {
				return -1
			}
			if a.Position > b.Position {
				return 1
			}
			return 0
		})
	}
	return out, int64(len(out)), nil
}

func (f *fakeWatchLater) Reorder(_ context.Context, accountID string, items []api.WatchLaterReorderItem, now int64) (int, error) {
	updated := 0
	for _, req := range items {
		for i := range f.items {
			if f.items[i].AccountID == accountID && f.items[i].TargetType == req.TargetType && f.items[i].TargetID == req.TargetID {
				f.items[i].Position = req.Position
				f.items[i].UpdatedAt = now
				updated++
			}
		}
	}
	return updated, nil
}

type fakeConsumption struct {
	items map[string]api.ConsumptionProgress
}

func (f *fakeConsumption) Sync(_ context.Context, in api.ConsumptionSyncInput) (api.ConsumptionProgress, bool, error) {
	if f.items == nil {
		f.items = map[string]api.ConsumptionProgress{}
	}
	key := in.AccountID + "|" + in.TargetType + "|" + in.TargetID
	if prev, ok := f.items[key]; ok && in.ClientUpdatedAt < prev.ClientUpdatedAt {
		return prev, false, nil
	}
	saved := api.ConsumptionProgress{
		AccountID:              in.AccountID,
		UID:                    in.UID,
		TargetType:             in.TargetType,
		TargetID:               in.TargetID,
		ReadPercent:            in.ReadPercent,
		ParagraphHash:          in.ParagraphHash,
		PositionSeconds:        in.PositionSeconds,
		DurationSeconds:        in.DurationSeconds,
		WatchedDurationSeconds: in.WatchedDurationSeconds,
		Completed:              in.Completed,
		Title:                  in.Title,
		DeviceID:               in.DeviceID,
		ClientUpdatedAt:        in.ClientUpdatedAt,
		UpdatedAt:              in.UpdatedAt,
	}
	f.items[key] = saved
	return saved, true, nil
}

func (f *fakeConsumption) Get(_ context.Context, accountID, targetType, targetID string) (api.ConsumptionProgress, bool, error) {
	v, ok := f.items[accountID+"|"+targetType+"|"+targetID]
	return v, ok, nil
}

func (f *fakeConsumption) List(_ context.Context, q api.ConsumptionListQuery) ([]api.ConsumptionProgress, int64, error) {
	var out []api.ConsumptionProgress
	for _, v := range f.items {
		if v.AccountID != q.AccountID {
			continue
		}
		if q.TargetType != "" && v.TargetType != q.TargetType {
			continue
		}
		out = append(out, v)
	}
	return out, int64(len(out)), nil
}

func TestHistoryModernUpsertAnchorPreservationAndI18n(t *testing.T) {
	st := &fakeHistory{}
	routes := fakeRoutes{}
	h := Handlers{
		Writer:    st,
		Reader:    st,
		Guard:     fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 15 {
		t.Fatalf("expected 15 history routes, got %d", len(routes))
	}

	// 1. Omitted anchor leaves UpsertInput.Anchor == nil (never clobbers existing anchor!)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/history/video/12345", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "video")
	req.SetPathValue("targetId", "12345")
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastUpsert.Anchor != nil {
		t.Fatalf("omitted anchor must stay nil: code=%d anchor=%v body=%s", rec.Code, st.lastUpsert.Anchor, rec.Body.String())
	}

	// 2. Explicit anchor sets value
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/history/video/12345", strings.NewReader(`{"anchor":"125.5"}`))
	req.SetPathValue("targetType", "video")
	req.SetPathValue("targetId", "12345")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || st.lastUpsert.Anchor == nil || *st.lastUpsert.Anchor != "125.5" {
		t.Fatalf("expected anchor 125.5, got %v", st.lastUpsert.Anchor)
	}

	// 3. Invalid targetType returns localized zh-Hans error
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/history/invalid/1", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "invalid")
	req.SetPathValue("targetId", "1")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/history/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"history.invalid_target"`) {
		t.Fatalf("unexpected invalid target response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 4. List paginated
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/history"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/history?targetType=video&query=abc&page=1&pageSize=10", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("unexpected list response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestWatchLaterQueueAutoRemoveAndConsumptionProgress(t *testing.T) {
	wl := &fakeWatchLater{cap: 2}
	prog := &fakeProgress{}
	cons := &fakeConsumption{}
	prefs := &fakePrefs{}
	rc := &fakeRuntimeCfg{raw: []byte(`{"watchLaterMaxItems":2,"autoRemovePercent":85.0,"autoRemoveFromWatchLater":true}`)}
	routes := fakeRoutes{}
	h := Handlers{
		Writer:      &fakeHistory{},
		Reader:      &fakeHistory{},
		Progress:    prog,
		WatchLater:  wl,
		Consumption: cons,
		RuntimeCfg:  rc,
		Preferences: prefs,
		Guard:       fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}},
		Responder:   stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Enqueue 2 items (video + article), 3rd hits cap 409 localized ko
	for _, tc := range []struct{ typ, id, body string }{
		{"video", "vid-1", `{"title":"Episode 1"}`},
		{"article", "art-1", `{"title":"Long Read"}`},
	} {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/me/watch-later/"+tc.typ+"/"+tc.id, strings.NewReader(tc.body))
		req.SetPathValue("targetType", tc.typ)
		req.SetPathValue("targetId", tc.id)
		rec := httptest.NewRecorder()
		routes["PUT /api/v1/me/watch-later/{targetType}/{targetId}"].ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("enqueue %s/%s failed: %d %s", tc.typ, tc.id, rec.Code, rec.Body.String())
		}
	}
	req := httptest.NewRequest(http.MethodPut, "/api/v1/me/watch-later/podcast/pod-1", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "podcast")
	req.SetPathValue("targetId", "pod-1")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"ko"}))
	rec := httptest.NewRecorder()
	routes["PUT /api/v1/me/watch-later/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || rec.Header().Get("Content-Language") != "ko" || !strings.Contains(rec.Body.String(), `"history.watch_later_full"`) {
		t.Fatalf("expected 409 ko watch_later_full, got %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 2. Reorder watch-later puts article first
	rec = httptest.NewRecorder()
	routes["PATCH /api/v1/me/watch-later/reorder"].ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPatch, "/api/v1/me/watch-later/reorder", strings.NewReader(`{"items":[{"targetType":"article","targetId":"art-1"},{"targetType":"video","targetId":"vid-1"}]}`)),
	)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"updatedCount":2`) {
		t.Fatalf("reorder failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/watch-later"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/watch-later?sort=position", nil))
	if rec.Code != http.StatusOK || strings.Index(rec.Body.String(), `"art-1"`) > strings.Index(rec.Body.String(), `"vid-1"`) {
		t.Fatalf("expected art-1 before vid-1 after reorder: %s", rec.Body.String())
	}

	// 3. Playback progress at 86% (>= 85% dynamic threshold) auto-removes vid-1 from watch-later!
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/playback-progress/vid-1", strings.NewReader(`{"partId":"1","positionSeconds":86,"durationSeconds":100,"clientUpdatedAt":1000}`))
	req.SetPathValue("videoRef", "vid-1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/playback-progress/{videoRef}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"watchLaterRemoved":true`) {
		t.Fatalf("expected playback progress auto-remove: %d %s", rec.Code, rec.Body.String())
	}
	if len(wl.items) != 1 || wl.items[0].TargetID != "art-1" {
		t.Fatalf("expected vid-1 removed from watch-later, remaining=%+v", wl.items)
	}

	// 4. Consumption progress for article at 90% auto-removes art-1 from watch-later + monotonic guard rejects stale timestamp
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/consumption-progress/article/art-1", strings.NewReader(`{"readPercent":90,"paragraphHash":"p-12","clientUpdatedAt":2000}`))
	req.SetPathValue("targetType", "article")
	req.SetPathValue("targetId", "art-1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"watchLaterRemoved":true`) || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("expected consumption auto-remove: %d %s", rec.Code, rec.Body.String())
	}
	if len(wl.items) != 0 {
		t.Fatalf("expected art-1 removed from watch-later, remaining=%+v", wl.items)
	}

	// Stale clientUpdatedAt is rejected monotonically
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/consumption-progress/article/art-1", strings.NewReader(`{"readPercent":10,"paragraphHash":"p-1","clientUpdatedAt":1500}`))
	req.SetPathValue("targetType", "article")
	req.SetPathValue("targetId", "art-1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"accepted":false`) || !strings.Contains(rec.Body.String(), `"p-12"`) {
		t.Fatalf("expected monotonic rejection preserving p-12: %d %s", rec.Code, rec.Body.String())
	}

	// 5. Cross-genre consumption progress (podcast, live) + GET single + GET list + 404 missing
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/consumption-progress/live/room-9", strings.NewReader(`{"watchedDurationSeconds":1800,"clientUpdatedAt":3000}`))
	req.SetPathValue("targetType", "live")
	req.SetPathValue("targetId", "room-9")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `1800`) {
		t.Fatalf("live consumption sync failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/consumption-progress/article/art-1", nil)
	req.SetPathValue("targetType", "article")
	req.SetPathValue("targetId", "art-1")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"p-12"`) {
		t.Fatalf("get consumption failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/me/consumption-progress/podcast/missing", nil)
	req.SetPathValue("targetType", "podcast")
	req.SetPathValue("targetId", "missing")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"history.consumption_not_found"`) {
		t.Fatalf("expected 404 consumption_not_found, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/me/consumption-progress"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/me/consumption-progress?targetType=live", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"room-9"`) || strings.Contains(rec.Body.String(), `"art-1"`) {
		t.Fatalf("list consumption filtered by live failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6. NoViewHistory preference prevents persistence
	prefs.noHistory = true
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/consumption-progress/qa/q-1", strings.NewReader(`{"readPercent":50,"clientUpdatedAt":4000}`))
	req.SetPathValue("targetType", "qa")
	req.SetPathValue("targetId", "q-1")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"persisted":false`) {
		t.Fatalf("expected persisted:false with NoViewHistory: %d %s", rec.Code, rec.Body.String())
	}
	if _, found := cons.items["acct-1|qa|q-1"]; found {
		t.Fatal("NoViewHistory must not persist consumption progress")
	}

	// 7. Auto-remove disabled in runtimecfg leaves item in queue
	prefs.noHistory = false
	rc.raw = []byte(`{"autoRemovePercent":80.0,"autoRemoveFromWatchLater":false}`)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/watch-later/podcast/pod-2", strings.NewReader(`{}`))
	req.SetPathValue("targetType", "podcast")
	req.SetPathValue("targetId", "pod-2")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/watch-later/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enqueue pod-2: %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPut, "/api/v1/me/consumption-progress/podcast/pod-2", strings.NewReader(`{"positionSeconds":95,"durationSeconds":100,"completed":true,"clientUpdatedAt":5000}`))
	req.SetPathValue("targetType", "podcast")
	req.SetPathValue("targetId", "pod-2")
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/me/consumption-progress/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"watchLaterRemoved":true`) || len(wl.items) != 1 {
		t.Fatalf("expected watch-later retained when autoRemoveFromWatchLater=false: code=%d len=%d body=%s", rec.Code, len(wl.items), rec.Body.String())
	}

	// 8. Delete single & clear all watch-later
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/me/watch-later/podcast/pod-2", nil)
	req.SetPathValue("targetType", "podcast")
	req.SetPathValue("targetId", "pod-2")
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/watch-later/{targetType}/{targetId}"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || len(wl.items) != 0 {
		t.Fatalf("delete single watch-later failed: code=%d len=%d", rec.Code, len(wl.items))
	}
	rec = httptest.NewRecorder()
	routes["DELETE /api/v1/me/watch-later"].ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/me/watch-later", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("clear watch-later failed: %d", rec.Code)
	}
}
