package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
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
	return json.NewDecoder(r.Body).Decode(dst) == nil
}

type fakeNotFound struct{}

func (fakeNotFound) Error() string  { return "not found" }
func (fakeNotFound) NotFound() bool { return true }

type fakeFollowing struct{ ids []string }

func (f fakeFollowing) FollowingAuthors(context.Context, string) ([]string, error) { return f.ids, nil }

type fakeGroups struct{}

func (fakeGroups) GroupAuthors(_ context.Context, _, id string) ([]string, error) {
	if id == "missing" {
		return nil, fakeNotFound{}
	}
	return []string{"author-1"}, nil
}

type fakeVideos struct {
	items []AuthorFeedItem
}

func (f fakeVideos) PageByAuthors(context.Context, []string, int, int) ([]AuthorFeedItem, int64, error) {
	if len(f.items) > 0 {
		return f.items, int64(len(f.items)), nil
	}
	return []AuthorFeedItem{{VideoUUID: "v-1", VideoID: 42, Title: "Hello", AuthorAccountID: "author-1", AuthorUID: 7}}, 1, nil
}
func (f fakeVideos) PageByAuthorsFiltered(ctx context.Context, authors []string, _ []int64, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	return f.PageByAuthors(ctx, authors, page, pageSize)
}
func (f fakeVideos) CursorByAuthors(_ context.Context, _ []string, _ []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error) {
	src := f.items
	if len(src) == 0 {
		src = []AuthorFeedItem{{VideoUUID: "v-1", VideoID: 42, Title: "Hello", UploadedAt: 1000, AuthorAccountID: "author-1", AuthorUID: 7}}
	}
	var filtered []AuthorFeedItem
	for _, it := range src {
		if hasCursor {
			if !(it.UploadedAt < beforeUploadDate || (it.UploadedAt == beforeUploadDate && it.VideoID < beforeVideoID)) {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	slices.SortFunc(filtered, func(a, b AuthorFeedItem) int {
		if a.UploadedAt != b.UploadedAt {
			if a.UploadedAt > b.UploadedAt {
				return -1
			}
			return 1
		}
		if a.VideoID != b.VideoID {
			if a.VideoID > b.VideoID {
				return -1
			}
			return 1
		}
		return 0
	})
	hasMore := len(filtered) > limit
	if hasMore {
		filtered = filtered[:limit]
	}
	return filtered, hasMore, nil
}

type fakeMoments struct {
	items []MomentFeedItem
}

func (f fakeMoments) CursorByAuthors(_ context.Context, _ string, _ []string, beforeTime int64, beforeID string, limit int) ([]MomentFeedItem, bool, error) {
	var filtered []MomentFeedItem
	hasCursor := beforeTime > 0 || beforeID != ""
	for _, it := range f.items {
		if hasCursor {
			switch {
			case beforeTime > 0 && beforeID != "":
				if !(it.CreatedAt < beforeTime || (it.CreatedAt == beforeTime && it.MomentID < beforeID)) {
					continue
				}
			case beforeTime > 0:
				if !(it.CreatedAt < beforeTime) {
					continue
				}
			default:
				if !(it.MomentID < beforeID) {
					continue
				}
			}
		}
		filtered = append(filtered, it)
	}
	slices.SortFunc(filtered, func(a, b MomentFeedItem) int {
		if a.CreatedAt != b.CreatedAt {
			if a.CreatedAt > b.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.MomentID, a.MomentID)
	})
	hasMore := len(filtered) > limit
	if hasMore {
		filtered = filtered[:limit]
	}
	return filtered, hasMore, nil
}

type fakeProfiles struct{}

func (fakeProfiles) BatchByAccountIDs(context.Context, []string) (map[string]ProfileCard, error) {
	return map[string]ProfileCard{"author-1": {AccountID: "author-1", UID: 7, Username: "alice", Nickname: "Alice"}}, nil
}
func (fakeProfiles) BatchByUIDs(context.Context, []int64) (map[int64]ProfileCard, error) {
	return nil, nil
}

func TestFeedDBFreeOrchestrationAndI18n(t *testing.T) {
	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"author-1"}},
		Groups:    fakeGroups{},
		Videos:    fakeVideos{},
		Profiles:  fakeProfiles{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Default following feed (kind omitted -> videos) hydrates uploader card cleanly
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?page=1&pageSize=10", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"uploaderUsername":"alice"`) || !strings.Contains(rec.Body.String(), `"videoId":42`) {
		t.Fatalf("unexpected feed response: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Missing groupId returns 404 localized zh-Hans
	req := httptest.NewRequest(http.MethodGet, "/api/v1/feed?groupId=missing", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Language") != "zh-Hans" || !strings.Contains(rec.Body.String(), `"feed.group_not_found"`) {
		t.Fatalf("unexpected missing group response: %d %s %s", rec.Code, rec.Header().Get("Content-Language"), rec.Body.String())
	}

	// 3. Invalid kind returns 422 localized zh-Hans
	req = httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=podcast", nil)
	req = req.WithContext(transport.WithAcceptedLocales(req.Context(), []string{"zh-Hans"}))
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"feed.invalid_kind"`) {
		t.Fatalf("unexpected invalid kind response: %d %s", rec.Code, rec.Body.String())
	}

	// 4. Optional Moments absent -> kind=moments returns empty cleanly
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=moments&limit=5", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("expected empty moments degradation when Moments is nil: %d %s", rec.Code, rec.Body.String())
	}
}

func TestFeedKindMomentsAndUnifiedTwoWayMergeSameMillisecondTieBreak(t *testing.T) {
	videos := fakeVideos{
		items: []AuthorFeedItem{
			{VideoUUID: "v-uuid-100", VideoID: 100, Title: "V100", UploadedAt: 5000, AuthorAccountID: "author-1", AuthorUID: 7},
			{VideoUUID: "v-uuid-90", VideoID: 90, Title: "V90 Tie", UploadedAt: 3000, AuthorAccountID: "author-1", AuthorUID: 7},
			{VideoUUID: "v-uuid-80", VideoID: 80, Title: "V80 Tie", UploadedAt: 3000, AuthorAccountID: "author-1", AuthorUID: 7},
			{VideoUUID: "v-uuid-10", VideoID: 10, Title: "V10 Old", UploadedAt: 1000, AuthorAccountID: "author-1", AuthorUID: 7},
		},
	}
	moments := fakeMoments{
		items: []MomentFeedItem{
			{MomentID: "mom-z", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "note", Title: "M-Z Top", CreatedAt: 6000},
			{MomentID: "mom-b", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "short", Body: "M-B Tie", CreatedAt: 3000},
			{MomentID: "mom-a", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "short", Body: "M-A Tie", CreatedAt: 3000},
			{MomentID: "mom-0", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "short", Body: "M-0 Old", CreatedAt: 2000},
		},
	}

	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"author-1"}},
		Videos:    videos,
		Moments:   moments,
		Profiles:  fakeProfiles{},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. kind=moments traverses all 4 moments in descending (createdAt, momentId) order
	var gotMoments []string
	var cursor string
	for {
		u := "/api/v1/feed?kind=moments&limit=2"
		if cursor != "" {
			u += "&cursor=" + url.QueryEscape(cursor)
		}
		rec := httptest.NewRecorder()
		routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("kind=moments failed: %d %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Data []FeedMomentData `json:"data"`
			Meta *transport.Meta  `json:"meta"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatal(err)
		}
		for _, item := range env.Data {
			if item.AuthorUsername != "alice" {
				t.Fatalf("expected hydrated author username alice, got %+v", item)
			}
			gotMoments = append(gotMoments, item.MomentID)
		}
		if env.Meta == nil || env.Meta.Page == nil || !env.Meta.Page.HasMore {
			break
		}
		cursor = env.Meta.Page.NextCursor
	}
	wantMoments := []string{"mom-z", "mom-b", "mom-a", "mom-0"}
	if !slices.Equal(gotMoments, wantMoments) {
		t.Fatalf("kind=moments order mismatch: got %v, want %v", gotMoments, wantMoments)
	}

	// 2. kind=all 2-way cursor merge with same-millisecond tie-break (t=3000 has V90, V80, mom-b, mom-a!)
	// Verify ZERO duplicates and ZERO missed items across page sizes 1, 2, 3, and 10!
	wantOrder := []string{
		"moment:m:mom-z",
		"video:" + videoMergeID(100),
		"video:" + videoMergeID(90),
		"video:" + videoMergeID(80),
		"moment:m:mom-b",
		"moment:m:mom-a",
		"moment:m:mom-0",
		"video:" + videoMergeID(10),
	}

	for _, pageSize := range []int{1, 2, 3, 10} {
		var collected []string
		seen := map[string]bool{}
		cursor = ""
		for steps := 0; steps < 20; steps++ {
			u := "/api/v1/feed?kind=all&limit=" + strconv.Itoa(pageSize)
			if cursor != "" {
				u += "&cursor=" + url.QueryEscape(cursor)
			}
			rec := httptest.NewRecorder()
			routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("kind=all limit=%d step=%d failed: %d %s", pageSize, steps, rec.Code, rec.Body.String())
			}
			var env struct {
				Data []UnifiedFeedItem `json:"data"`
				Meta *transport.Meta   `json:"meta"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatal(err)
			}
			for _, it := range env.Data {
				key := it.ItemType + ":" + it.ID
				if seen[key] {
					t.Fatalf("duplicate item %q at limit=%d step=%d", key, pageSize, steps)
				}
				seen[key] = true
				collected = append(collected, key)
			}
			if env.Meta == nil || env.Meta.Page == nil || !env.Meta.Page.HasMore {
				break
			}
			if env.Meta.Page.NextCursor == "" {
				t.Fatalf("hasMore=true but nextCursor empty at limit=%d step=%d", pageSize, steps)
			}
			cursor = env.Meta.Page.NextCursor
		}
		if !slices.Equal(collected, wantOrder) {
			t.Fatalf("kind=all limit=%d order mismatch:\n  got:  %v\n  want: %v", pageSize, collected, wantOrder)
		}
	}

	// 3. kind=videos remains 100% backward compatible (returns flat FeedVideoData array)
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=videos&limit=2", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"videoId":100`) || strings.Contains(rec.Body.String(), `"itemType"`) {
		t.Fatalf("kind=videos must keep backward compatible flat video schema: %d %s", rec.Code, rec.Body.String())
	}
}
