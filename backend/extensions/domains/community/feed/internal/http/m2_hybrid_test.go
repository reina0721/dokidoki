package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/registry"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

type fakeRuntimeCfg struct{ raw []byte }

func (f fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != "feed" || len(f.raw) == 0 {
		return nil, 0, false, nil
	}
	return f.raw, 1, true, nil
}

type fakeAliases struct{ byTarget map[string]string }

func (f fakeAliases) BatchAliases(_ context.Context, _ string, targetIDs []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range targetIDs {
		if a, ok := f.byTarget[id]; ok {
			out[id] = a
		}
	}
	return out, nil
}

type fakeBlocking struct {
	blockedAuthors []string
	blockedWord    string
}

func (f fakeBlocking) ForAccount(_ context.Context, viewer string) (BlockRuleSet, error) {
	authors := make([]*string, 0, len(f.blockedAuthors))
	for _, a := range f.blockedAuthors {
		v := a
		authors = append(authors, &v)
	}
	return BlockRuleSet{Viewer: viewer, Authors: authors}, nil
}

func (f fakeBlocking) TextFilter(_ context.Context, _ string) (func(string) bool, error) {
	if f.blockedWord == "" {
		return nil, nil
	}
	return func(s string) bool {
		return strings.Contains(strings.ToLower(s), strings.ToLower(f.blockedWord))
	}, nil
}

type memFeedStore struct {
	inbox      []api.InboxEntry
	watermarks map[string]api.Watermark
}

func (m *memFeedStore) BatchInsertInbox(_ context.Context, item content.FeedItem, recipients []string, expiresAt int64) (int, error) {
	inserted := 0
	for _, r := range recipients {
		dup := false
		for _, e := range m.inbox {
			if e.RecipientAccountID == r && e.Item.Kind == item.Kind && e.Item.ID == item.ID {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		m.inbox = append(m.inbox, api.InboxEntry{
			RecipientAccountID: r,
			Item:               item,
			MergeID:            api.MergeID(item),
			ExpiresAt:          expiresAt,
		})
		inserted++
	}
	return inserted, nil
}

func (m *memFeedStore) ListInbox(_ context.Context, q api.InboxQuery) ([]content.FeedItem, bool, error) {
	authorSet := map[string]bool{}
	for _, a := range q.AuthorAccountIDs {
		authorSet[a] = true
	}
	var filtered []api.InboxEntry
	for _, e := range m.inbox {
		if e.RecipientAccountID != q.RecipientAccountID {
			continue
		}
		if q.Now > 0 && e.ExpiresAt > 0 && e.ExpiresAt <= q.Now {
			continue
		}
		if len(authorSet) > 0 && !authorSet[e.Item.AuthorAccountID] {
			continue
		}
		if q.Kind != "" && q.Kind != api.KindAll && e.Item.Kind != q.Kind {
			continue
		}
		if q.AfterCreatedAt > 0 && e.Item.CreatedAt <= q.AfterCreatedAt {
			continue
		}
		if q.HasCursor {
			if q.BeforeMergeID != "" {
				if !(e.Item.CreatedAt < q.BeforeCreatedAt || (e.Item.CreatedAt == q.BeforeCreatedAt && e.MergeID < q.BeforeMergeID)) {
					continue
				}
			} else if !(e.Item.CreatedAt < q.BeforeCreatedAt) {
				continue
			}
		}
		filtered = append(filtered, e)
	}
	slices.SortFunc(filtered, func(a, b api.InboxEntry) int {
		if a.Item.CreatedAt != b.Item.CreatedAt {
			if a.Item.CreatedAt > b.Item.CreatedAt {
				return -1
			}
			return 1
		}
		return strings.Compare(b.MergeID, a.MergeID)
	})
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	hasMore := len(filtered) > limit
	if hasMore {
		filtered = filtered[:limit]
	}
	out := make([]content.FeedItem, 0, len(filtered))
	for _, e := range filtered {
		out = append(out, e.Item)
	}
	return out, hasMore, nil
}

func (m *memFeedStore) CountInboxUnread(ctx context.Context, recipient string, authors []string, kind string, after int64, capLimit int, now int64) (int, bool, error) {
	rows, hasMore, err := m.ListInbox(ctx, api.InboxQuery{
		RecipientAccountID: recipient,
		AuthorAccountIDs:   authors,
		Kind:               kind,
		AfterCreatedAt:     after,
		Limit:              capLimit,
		Now:                now,
	})
	return len(rows), hasMore, err
}

func (m *memFeedStore) UpsertWatermark(_ context.Context, accountID, kind string, lastReadAt int64, lastItemID string, now int64) (api.Watermark, error) {
	if m.watermarks == nil {
		m.watermarks = map[string]api.Watermark{}
	}
	norm, ok := api.NormalizeKind(kind)
	if !ok {
		return api.Watermark{}, api.ErrInvalidKind
	}
	wm := api.Watermark{
		AccountID:  accountID,
		Kind:       norm,
		LastReadAt: lastReadAt,
		LastItemID: lastItemID,
		UpdatedAt:  now,
	}
	m.watermarks[accountID+":"+norm] = wm
	return wm, nil
}

func (m *memFeedStore) GetWatermark(_ context.Context, accountID, kind string) (api.Watermark, bool, error) {
	norm, ok := api.NormalizeKind(kind)
	if !ok {
		return api.Watermark{}, false, api.ErrInvalidKind
	}
	wm, found := m.watermarks[accountID+":"+norm]
	return wm, found, nil
}

func makeMemoryFeedSource(kind string, items []content.FeedItem) content.FeedSource {
	return content.FeedSource{
		Kind: kind,
		ListFeed: func(_ context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			authorSet := map[string]bool{}
			for _, a := range q.AuthorAccountIDs {
				authorSet[a] = true
			}
			var filtered []content.FeedItem
			for _, it := range items {
				if !authorSet[it.AuthorAccountID] {
					continue
				}
				if q.HasCursor {
					if q.BeforeID != "" {
						if kind == api.KindVideo {
							if wantVID, err := strconv.ParseInt(q.BeforeID, 10, 64); err == nil {
								itemVID := api.ExtractInt64(it.Extra, "videoId")
								if !(it.CreatedAt < q.BeforeCreatedAt || (it.CreatedAt == q.BeforeCreatedAt && itemVID < wantVID)) {
									continue
								}
							} else if !(it.CreatedAt < q.BeforeCreatedAt || (it.CreatedAt == q.BeforeCreatedAt && it.ID < q.BeforeID)) {
								continue
							}
						} else if !(it.CreatedAt < q.BeforeCreatedAt || (it.CreatedAt == q.BeforeCreatedAt && it.ID < q.BeforeID)) {
							continue
						}
					} else if !(it.CreatedAt < q.BeforeCreatedAt) {
						continue
					}
				}
				filtered = append(filtered, it)
			}
			slices.SortFunc(filtered, func(a, b content.FeedItem) int {
				if a.CreatedAt != b.CreatedAt {
					if a.CreatedAt > b.CreatedAt {
						return -1
					}
					return 1
				}
				return strings.Compare(api.MergeID(b), api.MergeID(a))
			})
			limit := q.Limit
			if limit <= 0 {
				limit = 20
			}
			hasMore := len(filtered) > limit
			if hasMore {
				filtered = filtered[:limit]
			}
			return filtered, hasMore, nil
		},
	}
}

func TestNWayMultiGenreMergeDeduplicationBlockingAndAliases(t *testing.T) {
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	st := &memFeedStore{}

	// Push-fanout items into feed-inbox (including duplicates that ALSO exist in live sources,
	// a unique inbox-only post, and an item by a blocked author that must be filtered out!).
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind:            api.KindArticle,
		ID:              "art-tie-2",
		Title:           "Article Tie 2 (Inbox+Live Dup)",
		AuthorAccountID: "author-1",
		AuthorUID:       7,
		CreatedAt:       3000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind:            api.KindVideo,
		ID:              "v-uuid-100",
		Title:           "V100 (Inbox+Legacy Dup)",
		AuthorAccountID: "author-1",
		AuthorUID:       7,
		Partition:       "tech",
		CreatedAt:       5000,
		Extra:           map[string]any{"videoId": int64(100), "videoUuid": "v-uuid-100"},
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind:            api.KindPost,
		ID:              "post-inbox-only",
		Title:           "Circle Post Push-Only",
		AuthorAccountID: "author-1",
		AuthorUID:       7,
		CreatedAt:       4000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind:            api.KindArticle,
		ID:              "art-blocked-author",
		Title:           "Should Be Hidden",
		AuthorAccountID: "blocked-1",
		AuthorUID:       99,
		CreatedAt:       9000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())

	// Register passive feed.sources@1 for article, post, video (overlapping!), and live.
	srcs := registry.NewSources()
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindArticle, []content.FeedItem{
		{Kind: api.KindArticle, ID: "art-tie-2", Title: "Article Tie 2 (Inbox+Live Dup)", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3000},
		{Kind: api.KindArticle, ID: "art-tie-1", Title: "Article Tie 1", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3000},
		{Kind: api.KindArticle, ID: "art-spoiler", Title: "Contains spoiler word", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3500},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindPost, []content.FeedItem{
		{Kind: api.KindPost, ID: "post-tie", Title: "Circle Post Tie", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3000},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindVideo, []content.FeedItem{
		{Kind: api.KindVideo, ID: "v-uuid-100", Title: "V100", AuthorAccountID: "author-1", AuthorUID: 7, Partition: "tech", CreatedAt: 5000, Extra: map[string]any{"videoId": int64(100), "videoUuid": "v-uuid-100"}},
		{Kind: api.KindVideo, ID: "v-uuid-90", Title: "V90 Tie", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3000, Extra: map[string]any{"videoId": int64(90), "videoUuid": "v-uuid-90"}},
		{Kind: api.KindVideo, ID: "v-uuid-10", Title: "V10 Old", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 1000, Extra: map[string]any{"videoId": int64(10), "videoUuid": "v-uuid-10"}},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindLive, []content.FeedItem{
		{Kind: api.KindLive, ID: "live-tie", Title: "Live Tie", AuthorAccountID: "author-1", AuthorUID: 7, CreatedAt: 3000},
	}))

	videos := fakeVideos{items: []AuthorFeedItem{
		{VideoUUID: "v-uuid-100", VideoID: 100, Title: "V100", UploadedAt: 5000, AuthorAccountID: "author-1", AuthorUID: 7},
		{VideoUUID: "v-uuid-90", VideoID: 90, Title: "V90 Tie", UploadedAt: 3000, AuthorAccountID: "author-1", AuthorUID: 7},
		{VideoUUID: "v-uuid-10", VideoID: 10, Title: "V10 Old", UploadedAt: 1000, AuthorAccountID: "author-1", AuthorUID: 7},
	}}
	moments := fakeMoments{items: []MomentFeedItem{
		{MomentID: "mom-top", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "note", Title: "M Top", CreatedAt: 6000},
		{MomentID: "mom-tie", AuthorAccountID: "author-1", AuthorUID: 7, Kind: "short", Body: "M Tie", CreatedAt: 3000},
	}}

	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"author-1", "blocked-1"}},
		Videos:    videos,
		Moments:   moments,
		Sources:   srcs.Seal(),
		Store:     st,
		Profiles:  fakeProfiles{},
		Aliases:   fakeAliases{byTarget: map[string]string{"author-1": "My Best Creator"}},
		Blocking:  fakeBlocking{blockedAuthors: []string{"blocked-1"}, blockedWord: "spoiler"},
		Clock:     fixedClock{t: now},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// Expected deterministic (createdAt DESC, mergeID DESC) order across all 5 genres with ZERO duplicates and blocked items excluded!
	// At t=3000, merge prefix DESC order is: "v:" > "post:" > "m:" > "live:" > "article:"
	wantOrder := []string{
		"moment:m:mom-top",
		"video:" + videoMergeID(100),
		"post:post:post-inbox-only",
		"video:" + videoMergeID(90),
		"post:post:post-tie",
		"moment:m:mom-tie",
		"live:live:live-tie",
		"article:article:art-tie-2",
		"article:article:art-tie-1",
		"video:" + videoMergeID(10),
	}

	for _, pageSize := range []int{1, 2, 3, 5, 10} {
		var collected []string
		seen := map[string]bool{}
		cursor := ""
		for steps := 0; steps < 25; steps++ {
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
				// Verify viewer private alias hydration across ALL item types!
				switch it.ItemType {
				case api.KindVideo:
					if it.Video == nil || it.Video.UploaderAlias != "My Best Creator" {
						t.Fatalf("expected uploaderAlias hydrated on video %+v", it)
					}
				case api.KindMoment:
					if it.Moment == nil || it.Moment.AuthorAlias != "My Best Creator" {
						t.Fatalf("expected authorAlias hydrated on moment %+v", it)
					}
				default:
					if it.Content == nil || it.Content.AuthorAlias != "My Best Creator" {
						t.Fatalf("expected authorAlias hydrated on content %+v", it)
					}
				}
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
			cursor = env.Meta.Page.NextCursor
		}
		if !slices.Equal(collected, wantOrder) {
			t.Fatalf("N-way merge mismatch at limit=%d:\n  got:  %v\n  want: %v", pageSize, collected, wantOrder)
		}
	}

	// Verify plural alias normalization for single-genre filtering (articles == article, posts == post, video == videos, moment == moments).
	for _, tc := range []struct {
		query   string
		wantSub string
	}{
		{"/api/v1/feed?kind=article&limit=10", `"article:art-tie-2"`},
		{"/api/v1/feed?kind=articles&limit=10", `"article:art-tie-2"`},
		{"/api/v1/feed?kind=post&limit=10", `"post:post-inbox-only"`},
		{"/api/v1/feed?kind=posts&limit=10", `"post:post-inbox-only"`},
		{"/api/v1/feed?kind=video&limit=2", `"uploaderAlias":"My Best Creator"`},
		{"/api/v1/feed?kind=moment&limit=2", `"authorAlias":"My Best Creator"`},
		{"/api/v1/feed?kind=repost&limit=5", `"data":[]`},
		{"/api/v1/feed?kind=answer&limit=5", `"data":[]`},
	} {
		rec := httptest.NewRecorder()
		routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.query, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.wantSub) {
			t.Fatalf("%s unexpected response: status=%d body=%s", tc.query, rec.Code, rec.Body.String())
		}
	}
}

func TestFeedWatermarkAndUnreadCountDeltaAndCap(t *testing.T) {
	now := time.Date(2026, 12, 6, 16, 0, 0, 0, time.UTC)
	st := &memFeedStore{}
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindArticle, ID: "art-1", Title: "A1", AuthorAccountID: "author-1", CreatedAt: 1000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindArticle, ID: "art-2", Title: "A2", AuthorAccountID: "author-1", CreatedAt: 2000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = st.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindArticle, ID: "art-3", Title: "A3", AuthorAccountID: "author-1", CreatedAt: 3000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())

	// Also provide art-3 and art-4 + post-5 via live feed.sources@1 (art-3 overlaps inbox -> MUST NOT double count!)
	srcs := registry.NewSources()
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindArticle, []content.FeedItem{
		{Kind: api.KindArticle, ID: "art-3", Title: "A3", AuthorAccountID: "author-1", CreatedAt: 3000},
		{Kind: api.KindArticle, ID: "art-4", Title: "A4", AuthorAccountID: "author-1", CreatedAt: 4000},
	}))
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindPost, []content.FeedItem{
		{Kind: api.KindPost, ID: "post-5", Title: "P5", AuthorAccountID: "author-1", CreatedAt: 5000},
	}))

	routes := fakeRoutes{}
	h := Handlers{
		Following:  fakeFollowing{ids: []string{"author-1"}},
		Sources:    srcs.Seal(),
		Store:      st,
		RuntimeCfg: fakeRuntimeCfg{raw: []byte(`{"maxUnreadCount":3}`)},
		Clock:      fixedClock{t: now},
		Guard:      fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder:  stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Before any watermark -> 5 unique items total (art-1..4 + post-5), capped at maxUnreadCount=3!
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed/unread-count"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed/unread-count?kind=all", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("unread-count failed: %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data FeedUnreadCountData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.UnreadCount != 3 || !env.Data.Capped || env.Data.LastReadAt != 0 {
		t.Fatalf("expected capped unreadCount=3, got %+v", env.Data)
	}

	// 2. PUT /api/v1/feed/watermark sets lastReadAt=2500 -> only art-3 (3000), art-4 (4000), post-5 (5000) are unread -> exact 3, NOT capped!
	body := bytes.NewBufferString(`{"kind":"all","lastReadAt":2500,"lastItemId":"art-2"}`)
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/feed/watermark"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/feed/watermark", body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"lastReadAt":2500`) {
		t.Fatalf("put watermark failed: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed/unread-count"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed/unread-count?kind=all", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.UnreadCount != 3 || env.Data.Capped || env.Data.LastReadAt != 2500 {
		t.Fatalf("expected exact deduplicated unreadCount=3 capped=false lastReadAt=2500, got %+v", env.Data)
	}

	// 3. Kind-specific watermark with plural alias "articles" -> stored under "article", read via ?kind=article!
	body = bytes.NewBufferString(`{"kind":"articles","lastReadAt":3000,"lastItemId":"art-3"}`)
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/feed/watermark"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/feed/watermark", body))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"article"`) {
		t.Fatalf("put articles watermark failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed/unread-count"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed/unread-count?kind=article", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.UnreadCount != 1 || env.Data.Capped || env.Data.LastReadAt != 3000 {
		t.Fatalf("expected 1 unread article after 3000 (art-4), got %+v", env.Data)
	}

	// 4. Negative lastReadAt rejected with 422 feed.invalid_input.
	body = bytes.NewBufferString(`{"kind":"all","lastReadAt":-5}`)
	rec = httptest.NewRecorder()
	routes["PUT /api/v1/feed/watermark"].ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/feed/watermark", body))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"feed.invalid_input"`) {
		t.Fatalf("expected 422 feed.invalid_input, got %d %s", rec.Code, rec.Body.String())
	}
}

type spyInboxFeedStore struct {
	*memFeedStore
	lastInboxAuthors []string
}

func (s *spyInboxFeedStore) ListInbox(ctx context.Context, q api.InboxQuery) ([]content.FeedItem, bool, error) {
	s.lastInboxAuthors = slices.Clone(q.AuthorAccountIDs)
	return s.memFeedStore.ListInbox(ctx, q)
}

type fakeFollowerCounter struct {
	counts map[string]int64
}

func (f fakeFollowerCounter) BatchFollowerCounts(_ context.Context, ids []string) (map[string]int64, error) {
	out := make(map[string]int64, len(ids))
	for _, id := range ids {
		if c, ok := f.counts[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

type mapGroups struct {
	byGroup map[string][]string
}

func (g mapGroups) GroupAuthors(_ context.Context, _, id string) ([]string, error) {
	ids, ok := g.byGroup[id]
	if !ok {
		return nil, fakeNotFound{}
	}
	return ids, nil
}

type failIfCalledVideos struct{}

func (failIfCalledVideos) PageByAuthors(context.Context, []string, int, int) ([]AuthorFeedItem, int64, error) {
	panic("legacy Videos.PageByAuthors should not be called")
}
func (failIfCalledVideos) PageByAuthorsFiltered(context.Context, []string, []int64, int, int) ([]AuthorFeedItem, int64, error) {
	panic("legacy Videos.PageByAuthorsFiltered should not be called")
}
func (failIfCalledVideos) CursorByAuthors(context.Context, []string, []int64, int64, int64, bool, int) ([]AuthorFeedItem, bool, error) {
	panic("legacy Videos.CursorByAuthors must be skipped when feed.sources@1 already covers video")
}

type failIfCalledMoments struct{}

func (failIfCalledMoments) CursorByAuthors(context.Context, string, []string, int64, string, int) ([]MomentFeedItem, bool, error) {
	panic("legacy Moments.CursorByAuthors must be skipped when feed.sources@1 already covers moment")
}

func TestCollectMergedStreamsRecipientOnlyInboxCelebrityOnlyPullAndSkipDuplicateLegacyQueries(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	spyStore := &spyInboxFeedStore{memFeedStore: &memFeedStore{}}

	// Push-inbox contains an item from normal pushed author ("normal-1") AND a stale item from an unfollowed author ("unfollowed-9").
	_, _ = spyStore.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindPost, ID: "post-pushed", Title: "Pushed Post", AuthorAccountID: "normal-1", AuthorUID: 11, CreatedAt: 2000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())
	_, _ = spyStore.BatchInsertInbox(context.Background(), content.FeedItem{
		Kind: api.KindPost, ID: "post-stale", Title: "Unfollowed Post", AuthorAccountID: "unfollowed-9", AuthorUID: 99, CreatedAt: 3000,
	}, []string{"viewer-1"}, now.Add(24*time.Hour).UnixMilli())

	var pulledVideoAuthors []string
	srcs := registry.NewSources()
	_ = srcs.AddFeedSource(content.FeedSource{
		Kind: api.KindVideo,
		ListFeed: func(_ context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error) {
			pulledVideoAuthors = slices.Clone(q.AuthorAccountIDs)
			return []content.FeedItem{
				{Kind: api.KindVideo, ID: "v-celeb", Title: "Celeb Video", AuthorAccountID: "celeb-1", AuthorUID: 88, CreatedAt: 5000, Extra: map[string]any{"videoId": int64(501), "videoUuid": "v-celeb"}},
			}, false, nil
		},
	})
	_ = srcs.AddFeedSource(makeMemoryFeedSource(api.KindMoment, []content.FeedItem{
		{Kind: api.KindMoment, ID: "m-celeb", Title: "Celeb Moment", AuthorAccountID: "celeb-1", AuthorUID: 88, CreatedAt: 4000},
	}))

	routes := fakeRoutes{}
	h := Handlers{
		Following: fakeFollowing{ids: []string{"normal-1", "celeb-1"}},
		FollowerCounts: fakeFollowerCounter{counts: map[string]int64{
			"normal-1": 120,  // < CelebrityFollowerThreshold(5000): already pushed to inbox, MUST NOT be pull-queried!
			"celeb-1":  9000, // >= 5000: celebrity pull-mode!
		}},
		Groups:    mapGroups{byGroup: map[string][]string{"g-sub": {"normal-1"}}},
		Videos:    failIfCalledVideos{},
		Moments:   failIfCalledMoments{},
		Sources:   srcs.Seal(),
		Store:     spyStore,
		Clock:     fixedClock{t: now},
		Guard:     fakeGuard{p: access.Principal{AccountID: "viewer-1", UID: 10}},
		Responder: stubResponder{},
	}
	if err := h.Register(routes); err != nil {
		t.Fatal(err)
	}

	// 1. Default unified feed (no groupId): ListInbox MUST have nil AuthorAccountIDs, pull-query ONLY ["celeb-1"],
	// skip duplicate legacy h.Videos / h.Moments, and exclude stale unfollowed author items!
	rec := httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=all&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed failed: %d %s", rec.Code, rec.Body.String())
	}
	if len(spyStore.lastInboxAuthors) != 0 {
		t.Fatalf("expected feed-inbox queried by recipientAccountId alone (nil AuthorAccountIDs), got %v", spyStore.lastInboxAuthors)
	}
	if !slices.Equal(pulledVideoAuthors, []string{"celeb-1"}) {
		t.Fatalf("expected feed.sources@1 pull-queried ONLY for celebrity authors [celeb-1], got %v", pulledVideoAuthors)
	}
	bodyStr := rec.Body.String()
	if !strings.Contains(bodyStr, "v-celeb") || !strings.Contains(bodyStr, "m-celeb") || !strings.Contains(bodyStr, "post-pushed") {
		t.Fatalf("expected celebrity pulled + pushed inbox items merged, got %s", bodyStr)
	}
	if strings.Contains(bodyStr, "post-stale") {
		t.Fatalf("stale unfollowed inbox item leaked into feed: %s", bodyStr)
	}

	// 2. Group subset (?groupId=g-sub with only non-celebrity "normal-1"):
	// ListInbox receives AuthorAccountIDs=["normal-1"], and feed.sources@1 executes ZERO pull queries!
	pulledVideoAuthors = nil
	rec = httptest.NewRecorder()
	routes["GET /api/v1/feed"].ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/feed?kind=all&groupId=g-sub&limit=10", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/feed?groupId=g-sub failed: %d %s", rec.Code, rec.Body.String())
	}
	if !slices.Equal(spyStore.lastInboxAuthors, []string{"normal-1"}) {
		t.Fatalf("expected group subset inbox query to filter AuthorAccountIDs=[normal-1], got %v", spyStore.lastInboxAuthors)
	}
	if pulledVideoAuthors != nil {
		t.Fatalf("expected ZERO feed.sources@1 pull queries when group contains no celebrities, got %v", pulledVideoAuthors)
	}
}
