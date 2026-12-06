package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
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

type fakeDanmakuStore struct{}

func (fakeDanmakuStore) Emit(_ context.Context, in api.EmitInput) (api.Item, error) {
	return api.Item{
		DanmakuID:   "01950000-0000-7000-8000-000000000301",
		VideoUUID:   "vid-42",
		PartID:      api.NormalizePartID(in.PartID),
		TimeSeconds: in.TimeSeconds,
		Text:        in.Text,
		Color:       in.Color,
		Mode:        in.Mode,
		FontSize:    in.FontSize,
		Pool:        api.NormalizePool(in.Pool),
		Script:      in.Script,
	}, nil
}
func (fakeDanmakuStore) List(context.Context, api.RangeQuery) ([]api.Item, error) {
	return []api.Item{{DanmakuID: "d-1", PartID: 1, TimeSeconds: 12.5, Text: "2333", Color: "#FFFFFF", Mode: "scroll", FontSize: "medium", Pool: api.PoolStandard}}, nil
}
func (fakeDanmakuStore) Delete(context.Context, string, string, bool, int64) error { return nil }
func (fakeDanmakuStore) MigrateLegacyPartIDs(context.Context, int) (api.MigrationReport, error) {
	return api.MigrationReport{}, nil
}
func (fakeDanmakuStore) Upvote(context.Context, string, string, int64) (api.UpvoteState, error) {
	return api.UpvoteState{}, nil
}
func (fakeDanmakuStore) RemoveUpvote(context.Context, string, string) (api.UpvoteState, error) {
	return api.UpvoteState{}, nil
}
func (fakeDanmakuStore) UpsertMaskSegments(context.Context, api.UpsertMasksInput) (api.MaskBatchMeta, error) {
	return api.MaskBatchMeta{}, nil
}
func (fakeDanmakuStore) ListMaskSegments(context.Context, api.MaskQuery) (api.MaskList, error) {
	return api.MaskList{}, nil
}
func (fakeDanmakuStore) ResolveVideoOwnership(context.Context, string, string) (api.VideoOwnership, error) {
	return api.VideoOwnership{}, nil
}
func (fakeDanmakuStore) ListHistoryDates(context.Context, string, int, int) ([]api.HistoryDate, error) {
	return nil, nil
}
func (fakeDanmakuStore) ListHistory(context.Context, api.HistoryQuery) ([]api.Item, error) {
	return nil, nil
}
func (fakeDanmakuStore) SearchStudio(context.Context, api.StudioSearchQuery) ([]api.Item, int64, error) {
	return nil, 0, nil
}
func (fakeDanmakuStore) BatchAction(context.Context, api.BatchActionInput) (api.BatchActionReport, error) {
	return api.BatchActionReport{}, nil
}

func TestDanmakuBoundedRangeTextCapAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{Store: fakeDanmakuStore{}, Guard: fakeGuard{p: access.Principal{AccountID: "acct-1", UID: 10}}, Responder: stubResponder{}}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Emit valid danmaku -> 201 Created
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/danmaku", strings.NewReader(`{"timeSeconds":12.5,"text":"太强了！","color":"#ffaa00","mode":"top","fontSize":"large"}`))
	req.SetPathValue("videoRef", "42")
	rec := httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"color":"#FFAA00"`) {
		t.Fatalf("unexpected danmaku emit: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Oversized text (>200 runes) rejected localized zh-Hans
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/danmaku", strings.NewReader(`{"timeSeconds":1,"text":"`+strings.Repeat("弹", 201)+`"}`))
	req.SetPathValue("videoRef", "42")
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["POST /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Content-Language") != "zh-Hans" {
		t.Fatalf("expected 422 zh-Hans on >200 runes: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Invalid range fromSeconds > toSeconds rejected
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/danmaku?fromSeconds=50&toSeconds=10", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	routes["GET /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on inverted range, got %d", rec.Code)
	}
}

type memStore struct {
	ownerAccountID string
	items          []api.Item
	upvotes        map[string]map[string]bool
	masks          map[string]api.MaskList
	nextSeq        int
	legacyCount    int64
}

func newMemStore(owner string) *memStore {
	return &memStore{
		ownerAccountID: owner,
		upvotes:        map[string]map[string]bool{},
		masks:          map[string]api.MaskList{},
		legacyCount:    7,
	}
}

func (m *memStore) Emit(_ context.Context, in api.EmitInput) (api.Item, error) {
	partID := api.NormalizePartID(in.PartID)
	pool := api.NormalizePool(in.Pool)
	if (pool == api.PoolAdvancedScript || pool == api.PoolSubtitleProtected) && !in.PrivilegedPoolAllowed && in.AccountID != m.ownerAccountID {
		return api.Item{}, api.ErrPoolForbidden
	}
	if pool == api.PoolAdvancedScript {
		var vidCnt, userCnt int
		for _, it := range m.items {
			if it.PartID == partID && it.Pool == api.PoolAdvancedScript {
				vidCnt++
				if it.AccountID == in.AccountID {
					userCnt++
				}
			}
		}
		if (in.QuotasConfigured || in.AdvancedQuotaPerVideo > 0) && vidCnt >= in.AdvancedQuotaPerVideo {
			return api.Item{}, api.ErrQuotaExceeded
		}
		if (in.QuotasConfigured || in.AdvancedQuotaPerUser > 0) && userCnt >= in.AdvancedQuotaPerUser {
			return api.Item{}, api.ErrQuotaExceeded
		}
	}
	m.nextSeq++
	created := in.Now
	if created == 0 {
		created = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC).UnixMilli()
	}
	it := api.Item{
		DanmakuID:   fmt.Sprintf("dm-%d", m.nextSeq),
		VideoUUID:   "vid-uuid-42",
		VideoID:     42,
		PartID:      partID,
		AccountID:   in.AccountID,
		TimeSeconds: in.TimeSeconds,
		Text:        in.Text,
		Color:       in.Color,
		Mode:        in.Mode,
		FontSize:    in.FontSize,
		Pool:        pool,
		Script:      in.Script,
		DayKey:      time.UnixMilli(created).UTC().Format("2006-01-02"),
		CreatedAt:   created,
	}
	m.items = append(m.items, it)
	return it, nil
}

func (m *memStore) List(_ context.Context, q api.RangeQuery) ([]api.Item, error) {
	partID := api.NormalizePartID(q.PartID)
	var out []api.Item
	for _, it := range m.items {
		if it.PartID != partID {
			continue
		}
		if q.Pool != "" && it.Pool != q.Pool {
			continue
		}
		cp := it
		if q.ViewerAccountID != "" && m.upvotes[it.DanmakuID][q.ViewerAccountID] {
			cp.ViewerUpvoted = true
		}
		out = append(out, cp)
	}
	return out, nil
}

func (m *memStore) Delete(context.Context, string, string, bool, int64) error { return nil }

func (m *memStore) MigrateLegacyPartIDs(_ context.Context, limit int) (api.MigrationReport, error) {
	n := min(m.legacyCount, int64(limit))
	m.legacyCount -= n
	return api.MigrationReport{MatchedCount: n, ModifiedCount: n, RemainingCount: m.legacyCount}, nil
}

func (m *memStore) Upvote(_ context.Context, id, acct string, _ int64) (api.UpvoteState, error) {
	for i := range m.items {
		if m.items[i].DanmakuID == id {
			if m.upvotes[id] == nil {
				m.upvotes[id] = map[string]bool{}
			}
			if !m.upvotes[id][acct] {
				m.upvotes[id][acct] = true
				m.items[i].UpvoteCount++
			}
			return api.UpvoteState{DanmakuID: id, UpvoteCount: m.items[i].UpvoteCount, ViewerUpvoted: true}, nil
		}
	}
	return api.UpvoteState{}, api.ErrNotFound
}

func (m *memStore) RemoveUpvote(_ context.Context, id, acct string) (api.UpvoteState, error) {
	for i := range m.items {
		if m.items[i].DanmakuID == id {
			if m.upvotes[id] != nil && m.upvotes[id][acct] {
				delete(m.upvotes[id], acct)
				if m.items[i].UpvoteCount > 0 {
					m.items[i].UpvoteCount--
				}
			}
			return api.UpvoteState{DanmakuID: id, UpvoteCount: m.items[i].UpvoteCount, ViewerUpvoted: false}, nil
		}
	}
	return api.UpvoteState{}, api.ErrNotFound
}

func (m *memStore) UpsertMaskSegments(_ context.Context, in api.UpsertMasksInput) (api.MaskBatchMeta, error) {
	if !in.IsAdmin && in.ActorAccountID != m.ownerAccountID {
		return api.MaskBatchMeta{}, api.ErrForbidden
	}
	key := fmt.Sprintf("vid-uuid-42:%d", in.PartID)
	cur := m.masks[key]
	ver := cur.Version + 1
	segs := make([]api.MaskSegment, len(in.Segments))
	for i, s := range in.Segments {
		s.Version = ver
		segs[i] = s
	}
	m.masks[key] = api.MaskList{VideoUUID: "vid-uuid-42", PartID: in.PartID, Version: ver, Segments: segs}
	return api.MaskBatchMeta{VideoUUID: "vid-uuid-42", PartID: in.PartID, Version: ver, SegmentCount: len(segs)}, nil
}

func (m *memStore) ListMaskSegments(_ context.Context, q api.MaskQuery) (api.MaskList, error) {
	key := fmt.Sprintf("vid-uuid-42:%d", q.PartID)
	list := m.masks[key]
	if list.VideoUUID == "" {
		return api.MaskList{VideoUUID: "vid-uuid-42", PartID: q.PartID}, nil
	}
	var filtered []api.MaskSegment
	for _, s := range list.Segments {
		if q.FromMs != nil && s.EndMs < *q.FromMs {
			continue
		}
		if q.ToMs != nil && s.StartMs > *q.ToMs {
			continue
		}
		filtered = append(filtered, s)
	}
	return api.MaskList{VideoUUID: list.VideoUUID, PartID: list.PartID, Version: list.Version, Segments: filtered}, nil
}

func (m *memStore) ResolveVideoOwnership(_ context.Context, ref, _ string) (api.VideoOwnership, error) {
	if ref == "missing" {
		return api.VideoOwnership{}, api.ErrVideoNotFound
	}
	return api.VideoOwnership{VideoUUID: "vid-uuid-42", VideoID: 42, AuthorAccountID: m.ownerAccountID, Published: true}, nil
}

func (m *memStore) ListHistoryDates(_ context.Context, _ string, partID, _ int) ([]api.HistoryDate, error) {
	counts := map[string]int64{}
	for _, it := range m.items {
		if it.PartID == partID {
			counts[it.DayKey]++
		}
	}
	var out []api.HistoryDate
	for d, c := range counts {
		out = append(out, api.HistoryDate{Date: d, Count: c})
	}
	return out, nil
}

func (m *memStore) ListHistory(_ context.Context, q api.HistoryQuery) ([]api.Item, error) {
	var out []api.Item
	for _, it := range m.items {
		if it.PartID == q.PartID && it.CreatedAt < q.EndOfDayExclusiveMs {
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *memStore) SearchStudio(_ context.Context, q api.StudioSearchQuery) ([]api.Item, int64, error) {
	if q.ActorAccountID != m.ownerAccountID {
		return nil, 0, api.ErrForbidden
	}
	var out []api.Item
	for _, it := range m.items {
		if q.PartID > 0 && it.PartID != q.PartID {
			continue
		}
		if q.Pool != "" && it.Pool != q.Pool {
			continue
		}
		if q.Query != "" && !strings.Contains(strings.ToLower(it.Text), strings.ToLower(q.Query)) {
			continue
		}
		out = append(out, it)
	}
	return out, int64(len(out)), nil
}

func (m *memStore) BatchAction(_ context.Context, in api.BatchActionInput) (api.BatchActionReport, error) {
	if in.ActorAccountID != m.ownerAccountID {
		return api.BatchActionReport{}, api.ErrForbidden
	}
	idSet := map[string]bool{}
	for _, id := range in.DanmakuIDs {
		idSet[id] = true
	}
	var affected int64
	var remaining []api.Item
	for _, it := range m.items {
		if !idSet[it.DanmakuID] {
			remaining = append(remaining, it)
			continue
		}
		switch in.Action {
		case api.BatchActionDelete:
			affected++
		case api.BatchActionProtect:
			it.Pool = api.PoolSubtitleProtected
			affected++
			remaining = append(remaining, it)
		case api.BatchActionUnprotect:
			if it.Pool == api.PoolSubtitleProtected {
				it.Pool = api.PoolStandard
				affected++
			}
			remaining = append(remaining, it)
		}
	}
	m.items = remaining
	return api.BatchActionReport{Action: in.Action, RequestedCount: len(in.DanmakuIDs), AffectedCount: affected}, nil
}

type stubRuntimeCfg struct{ raw []byte }

func (r stubRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "danmaku" || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 1, true, nil
}

type stubRealtime struct {
	rooms  []string
	events []string
}

func (r *stubRealtime) PublishRoom(_ context.Context, room, ev string, _ []byte) error {
	r.rooms = append(r.rooms, room)
	r.events = append(r.events, ev)
	return nil
}
func (r *stubRealtime) PublishUser(context.Context, string, string, []byte) error { return nil }

type stubFilter struct{}

func (stubFilter) Check(_ context.Context, text string) contentfilter.Decision {
	if strings.Contains(text, "FORBIDDEN_WORD") {
		return contentfilter.Decision{Action: contentfilter.ActionReject}
	}
	if strings.Contains(text, "MASK_ME") {
		return contentfilter.Decision{Action: contentfilter.ActionMask, Sanitized: strings.ReplaceAll(text, "MASK_ME", "***")}
	}
	return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
}

type stubEnqueuer struct {
	reqs      []jobs.Request
	duplicate bool
}

func (e *stubEnqueuer) Enqueue(_ context.Context, req jobs.Request) (string, error) {
	if e.duplicate {
		return "", jobs.ErrDuplicateJob
	}
	e.reqs = append(e.reqs, req)
	return "job-mask-1", nil
}
func (e *stubEnqueuer) CancelByDedupe(context.Context, string) error { return nil }
func (e *stubEnqueuer) GetStatus(context.Context, string) (jobs.Record, bool, error) {
	return jobs.Record{}, false, nil
}

type stubAudit struct{ actions []string }

func (a *stubAudit) Record(_ context.Context, ev audit.Event) error {
	a.actions = append(a.actions, ev.Action.String())
	return nil
}

type stubAccounts struct{ roles map[string][]string }

func (a stubAccounts) ByAccountID(_ context.Context, id string) (AccountSummary, bool, error) {
	roles, ok := a.roles[id]
	return AccountSummary{AccountID: id, Roles: roles}, ok, nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestDanmakuAdvancedSuiteEndToEnd(t *testing.T) {
	st := newMemStore("author-1")
	rt := &stubRealtime{}
	enq := &stubEnqueuer{}
	aud := &stubAudit{}
	cfg := stubRuntimeCfg{raw: []byte(`{"highUpvoteThreshold":2,"advancedScriptQuotaPerVideo":2,"advancedScriptQuotaPerUser":1,"advancedScriptAllowedRoles":["scripter"]}`)}
	accts := stubAccounts{roles: map[string][]string{"viewer-scripter": {"scripter"}}}

	routesFor := func(p access.Principal, clk time.Time) fakeRoutes {
		routes := fakeRoutes{}
		h := Handlers{
			Store:      st,
			Guard:      fakeGuard{p: p},
			Responder:  stubResponder{},
			Audit:      aud,
			Clock:      fixedClock{t: clk},
			RuntimeCfg: cfg,
			Enqueuer:   enq,
			Realtime:   rt,
			Filter:     stubFilter{},
			Accounts:   accts,
		}
		if err := h.Register(routes); err != nil {
			t.Fatal(err)
		}
		return routes
	}

	day1 := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
	authorRoutes := routesFor(access.Principal{AccountID: "author-1", UID: 1}, day1)

	// 1. Multi-P partId isolation + contentfilter mask + realtime PublishRoom
	req := httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/parts/2/danmaku", strings.NewReader(`{"timeSeconds":5,"text":"hello MASK_ME world"}`))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec := httptest.NewRecorder()
	authorRoutes["POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"text":"hello *** world"`) || !strings.Contains(rec.Body.String(), `"partId":2`) {
		t.Fatalf("unexpected part2 emit: %d %s", rec.Code, rec.Body.String())
	}
	if len(rt.rooms) != 1 || rt.rooms[0] != "video:vid-uuid-42" || rt.events[0] != "danmaku.new" {
		t.Fatalf("expected realtime publish to video:vid-uuid-42/danmaku.new, got rooms=%v events=%v", rt.rooms, rt.events)
	}

	// ContentFilter reject
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/danmaku", strings.NewReader(`{"timeSeconds":6,"text":"FORBIDDEN_WORD"}`))
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	authorRoutes["POST /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "danmaku.content_rejected") {
		t.Fatalf("expected contentfilter reject 422, got %d %s", rec.Code, rec.Body.String())
	}

	// Part 1 should NOT see Part 2 danmaku
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/danmaku?partId=1", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/videos/{videoRef}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "hello *** world") {
		t.Fatalf("part 1 leaked part 2 danmaku: %d %s", rec.Code, rec.Body.String())
	}

	// Admin migrate-parts route
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/danmaku/migrate-parts", strings.NewReader(`{"limit":5}`))
	rec = httptest.NewRecorder()
	authorRoutes["POST /api/v1/admin/danmaku/migrate-parts"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"modifiedCount":5`) || !strings.Contains(rec.Body.String(), `"remainingCount":2`) {
		t.Fatalf("unexpected migrate-parts response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Idempotent Upvote & High-Upvote Weight (threshold=2 from runtimecfg!)
	for i := 0; i < 2; i++ {
		req = httptest.NewRequest(http.MethodPut, "/api/v1/danmaku/dm-1/upvote", nil)
		req.SetPathValue("danmakuId", "dm-1")
		rec = httptest.NewRecorder()
		authorRoutes["PUT /api/v1/danmaku/{danmakuId}/upvote"].ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"upvoteCount":1`) || !strings.Contains(rec.Body.String(), `"highWeight":false`) {
			t.Fatalf("upvote attempt %d unexpected: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	viewer2Routes := routesFor(access.Principal{AccountID: "viewer-2", UID: 2}, day2)
	req = httptest.NewRequest(http.MethodPut, "/api/v1/danmaku/dm-1/upvote", nil)
	req.SetPathValue("danmakuId", "dm-1")
	rec = httptest.NewRecorder()
	viewer2Routes["PUT /api/v1/danmaku/{danmakuId}/upvote"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"upvoteCount":2`) || !strings.Contains(rec.Body.String(), `"highWeight":true`) {
		t.Fatalf("second distinct upvote should trigger highWeight=true: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/danmaku/dm-1/upvote", nil)
	req.SetPathValue("danmakuId", "dm-1")
	rec = httptest.NewRecorder()
	viewer2Routes["DELETE /api/v1/danmaku/{danmakuId}/upvote"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"upvoteCount":1`) || !strings.Contains(rec.Body.String(), `"viewerUpvoted":false`) {
		t.Fatalf("remove upvote failed: %d %s", rec.Code, rec.Body.String())
	}

	// 3. Anti-Occlusion Masks: reject malicious SVG, accept clean SVG, ETag + 304, enqueue job
	badMask := `{"format":"svg","segments":[{"segmentIndex":0,"startMs":0,"endMs":10000,"keyframes":[{"timeMs":0,"svg":"<svg xmlns=\"http://www.w3.org/2000/svg\" onload=\"alert(1)\"><script>x()</script></svg>"}]}]}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/videos/42/parts/2/danmaku-masks", strings.NewReader(badMask))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	authorRoutes["PUT /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "danmaku.invalid_mask") {
		t.Fatalf("malicious SVG must be rejected: %d %s", rec.Code, rec.Body.String())
	}

	goodMask := `{"format":"svg","segments":[{"segmentIndex":0,"startMs":0,"endMs":10000,"keyframes":[{"timeMs":0,"svg":"<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 1920 1080\"><rect x=\"0\" y=\"900\" width=\"1920\" height=\"180\" fill=\"#000000\"/></svg>"}]}]}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/videos/42/parts/2/danmaku-masks", strings.NewReader(goodMask))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	authorRoutes["PUT /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":1`) {
		t.Fatalf("clean SVG upsert failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/parts/2/danmaku-masks?fromMs=0&toMs=5000", nil)
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks"].ServeHTTP(rec, req)
	etag := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || etag == "" {
		t.Fatalf("mask get failed: %d etag=%q body=%s", rec.Code, etag, rec.Body.String())
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/parts/2/danmaku-masks?fromMs=0&toMs=5000", nil)
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	req.Header.Set("If-None-Match", etag)
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/parts/2/danmaku-masks/generate", strings.NewReader(`{"durationMs":30000,"mode":"combined"}`))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	authorRoutes["POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku-masks/generate"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || len(enq.reqs) != 1 || enq.reqs[0].Kind != api.JobKindGenerateMask {
		t.Fatalf("mask generate enqueue failed: %d %s reqs=%+v", rec.Code, rec.Body.String(), enq.reqs)
	}

	// 4. Advanced Script Pool: unauthorized denied, role-allowed succeeds, quota enforced
	scriptBody := `{"timeSeconds":10,"text":"BOSS INCOMING","pool":"advanced_script","script":{"x":10,"y":20,"endX":80,"endY":20,"durationMs":3000,"opacity":0.9,"fontFamily":"Inter, sans-serif","zIndex":10,"anchor":"center","rotationDeg":15}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/parts/2/danmaku", strings.NewReader(scriptBody))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	viewer2Routes["POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "danmaku.pool_forbidden") {
		t.Fatalf("unauthorized user must be forbidden from advanced_script: %d %s", rec.Code, rec.Body.String())
	}

	scripterRoutes := routesFor(access.Principal{AccountID: "viewer-scripter", UID: 3}, day2)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/parts/2/danmaku", strings.NewReader(scriptBody))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	scripterRoutes["POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"pool":"advanced_script"`) {
		t.Fatalf("role-authorized scripter should succeed: %d %s", rec.Code, rec.Body.String())
	}

	// Second emit by same scripter hits advancedScriptQuotaPerUser=1 -> 409 Conflict
	req = httptest.NewRequest(http.MethodPost, "/api/v1/videos/42/parts/2/danmaku", strings.NewReader(scriptBody))
	req.SetPathValue("videoRef", "42")
	req.SetPathValue("partId", "2")
	rec = httptest.NewRecorder()
	scripterRoutes["POST /api/v1/videos/{videoRef}/parts/{partId}/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "danmaku.quota_exceeded") {
		t.Fatalf("expected 409 quota_exceeded on second script emit: %d %s", rec.Code, rec.Body.String())
	}

	// 5. History dates + day1 snapshot excludes day2 danmaku
	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/danmaku/history/dates?partId=2", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/videos/{videoRef}/danmaku/history/dates"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2026-05-01") || !strings.Contains(rec.Body.String(), "2026-05-02") {
		t.Fatalf("unexpected history dates: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/videos/42/danmaku/history?date=2026-05-01&partId=2", nil)
	req.SetPathValue("videoRef", "42")
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/videos/{videoRef}/danmaku/history"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello *** world") || strings.Contains(rec.Body.String(), "BOSS INCOMING") {
		t.Fatalf("day1 snapshot must include day1 and exclude day2: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Studio search & batch protect/delete
	req = httptest.NewRequest(http.MethodGet, "/api/v1/studio/danmaku?videoRef=42&q=BOSS&page=1&pageSize=10", nil)
	rec = httptest.NewRecorder()
	authorRoutes["GET /api/v1/studio/danmaku"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BOSS INCOMING") || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("studio search failed: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/studio/danmaku/batch-action", strings.NewReader(`{"action":"protect","danmakuIds":["dm-1"]}`))
	rec = httptest.NewRecorder()
	authorRoutes["POST /api/v1/studio/danmaku/batch-action"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"affectedCount":1`) {
		t.Fatalf("studio batch protect failed: %d %s", rec.Code, rec.Body.String())
	}

	// Non-owner cannot run studio batch-action
	req = httptest.NewRequest(http.MethodPost, "/api/v1/studio/danmaku/batch-action", strings.NewReader(`{"action":"delete","danmakuIds":["dm-1"]}`))
	rec = httptest.NewRecorder()
	viewer2Routes["POST /api/v1/studio/danmaku/batch-action"].ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-owner studio batch must be 403, got %d %s", rec.Code, rec.Body.String())
	}
}
