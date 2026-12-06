package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/locales"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type FollowingAuthors interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}

type GroupAuthors interface {
	GroupAuthors(ctx context.Context, owner, group string) ([]string, error)
}

type AuthorFeedItem = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Description     string
	Duration        float64
	UploadedAt      int64
	EditedAt        int64
	WatchedCount    int64
	AuthorAccountID string
	AuthorUID       int64
}

type AuthorVideos interface {
	PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error)
	PageByAuthorsFiltered(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, page, pageSize int) ([]AuthorFeedItem, int64, error)
	CursorByAuthors(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error)
}

type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

type feedCursor struct {
	U int64 `json:"u"`
	V int64 `json:"v"`
}

type Handlers struct {
	Following FollowingAuthors
	Groups    GroupAuthors
	Videos    AuthorVideos
	Profiles  ProfileCards
	Blocking  ContentPolicy
	Guard     Guard
	Responder transport.Responder
}

func (h Handlers) Register(routes transport.Routes) error {
	rt := transport.Route{
		ID:             "GET /api/v1/feed",
		Method:         http.MethodGet,
		Path:           "/api/v1/feed",
		OperationOwner: "feed",
		OperationName:  "GET /api/v1/feed",
		Handle:         h.Guard.RequireSession(h.getFeed),
	}
	return routes.AddRoute(rt)
}

func (h Handlers) writeErr(w http.ResponseWriter, r *http.Request, status int, code string, details ...transport.FieldError) {
	w.Header().Set("Cache-Control", "no-store")
	transport.WriteError(h.Responder, w, r, locales.Catalog(), status, code, nil, details...)
}

func filterFeedText(items []AuthorFeedItem, match func(string) bool) []AuthorFeedItem {
	if match == nil || len(items) == 0 {
		return items
	}
	kept := make([]AuthorFeedItem, 0, len(items))
	for _, it := range items {
		if match(it.Title) || match(it.Description) {
			continue
		}
		kept = append(kept, it)
	}
	return kept
}

func (h Handlers) resolveBlockPolicy(ctx context.Context, accountID string, authors []string) ([]string, []int64, func(string) bool) {
	if h.Blocking == nil || accountID == "" {
		return authors, nil, nil
	}
	rules, err := h.Blocking.ForAccount(ctx, accountID)
	if err != nil {
		return authors, nil, nil
	}
	if len(rules.Authors) > 0 && len(authors) > 0 {
		blocked := make(map[string]struct{}, len(rules.Authors))
		for _, a := range rules.Authors {
			if a != nil && *a != "" {
				blocked[*a] = struct{}{}
			}
		}
		if len(blocked) > 0 {
			filtered := make([]string, 0, len(authors))
			for _, id := range authors {
				if _, skip := blocked[id]; !skip {
					filtered = append(filtered, id)
				}
			}
			authors = filtered
		}
	}
	var excludedTags []int64
	if len(rules.Tags) > 0 {
		seen := make(map[int64]struct{}, len(rules.Tags))
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
				tid := int64(t)
				if _, dup := seen[tid]; !dup {
					seen[tid] = struct{}{}
					excludedTags = append(excludedTags, tid)
				}
			}
		}
	}
	textMatch, _ := h.Blocking.TextFilter(ctx, accountID)
	return authors, excludedTags, textMatch
}

func (h Handlers) hydrate(ctx context.Context, items []AuthorFeedItem) []FeedVideoData {
	seen := make(map[string]struct{}, len(items))
	authorIDs := make([]string, 0, len(items))
	for _, it := range items {
		if it.AuthorAccountID != "" {
			if _, ok := seen[it.AuthorAccountID]; !ok {
				seen[it.AuthorAccountID] = struct{}{}
				authorIDs = append(authorIDs, it.AuthorAccountID)
			}
		}
	}
	var profiles map[string]ProfileCard
	if h.Profiles != nil && len(authorIDs) > 0 {
		if cards, pErr := h.Profiles.BatchByAccountIDs(ctx, authorIDs); pErr == nil {
			profiles = cards
		}
	}
	out := make([]FeedVideoData, 0, len(items))
	for _, it := range items {
		card := FeedVideoData{
			VideoUUID:    it.VideoUUID,
			VideoID:      it.VideoID,
			Title:        it.Title,
			Cover:        it.Cover,
			Description:  it.Description,
			Duration:     it.Duration,
			WatchedCount: it.WatchedCount,
			UploaderUID:  it.AuthorUID,
			UploadedAt:   formatMillis(it.UploadedAt),
			UpdatedAt:    formatMillis(it.EditedAt),
		}
		if prof, ok := profiles[it.AuthorAccountID]; ok {
			card.UploaderUsername = prof.Username
			card.UploaderNickname = prof.Nickname
			card.UploaderAvatar = prof.Avatar
			if card.UploaderUID == 0 {
				card.UploaderUID = prof.UID
			}
		}
		out = append(out, card)
	}
	return out
}

func (h Handlers) getFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	cursorMode := q.Has("cursor") || (q.Has("limit") && !q.Has("page") && !q.Has("pageSize"))

	var (
		pg        transport.OffsetPage
		cp        transport.CursorPage
		cur       feedCursor
		hasCursor bool
	)
	if cursorMode {
		var errs []transport.FieldError
		cp, errs = transport.ParseCursorPage(q, 20, 100)
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
			return
		}
		if cp.Cursor != "" {
			if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.U < 0 || cur.V < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
				return
			}
			hasCursor = true
		}
	} else {
		var errs []transport.FieldError
		pg, errs = transport.ParseOffsetPage(q, 20, 100, nil, "", "")
		if len(errs) > 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
			return
		}
	}

	groupID := strings.TrimSpace(q.Get("groupId"))
	var (
		authors []string
		err     error
	)
	if groupID != "" {
		if h.Groups == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		authors, err = h.Groups.GroupAuthors(r.Context(), p.AccountID, groupID)
		if err != nil {
			var nf interface{ NotFound() bool }
			if errors.As(err, &nf) && nf.NotFound() {
				h.writeErr(w, r, http.StatusNotFound, "feed.group_not_found")
				return
			}
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
	} else {
		if h.Following == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		authors, err = h.Following.FollowingAuthors(r.Context(), p.AccountID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
	}
	authors, excludedTags, textMatch := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	if len(authors) == 0 {
		if cursorMode {
			h.Responder.OK(w, r, []FeedVideoData{}, &transport.Meta{
				Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
			})
		} else {
			h.Responder.OK(w, r, []FeedVideoData{}, &transport.Meta{
				Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: 0, HasMore: false},
			})
		}
		return
	}
	if h.Videos == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}

	if cursorMode {
		raw, hasMore, err := h.Videos.CursorByAuthors(r.Context(), authors, excludedTags, cur.U, cur.V, hasCursor, cp.Limit)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		var lastScanned AuthorFeedItem
		hasLast := len(raw) > 0
		if hasLast {
			lastScanned = raw[len(raw)-1]
		}
		items := filterFeedText(raw, textMatch)
		// Backfill at most 1 extra page when post-query text filtering removes items.
		if textMatch != nil && len(items) < cp.Limit && hasMore && hasLast {
			extra, extraMore, extraErr := h.Videos.CursorByAuthors(r.Context(), authors, excludedTags, lastScanned.UploadedAt, lastScanned.VideoID, true, cp.Limit)
			if extraErr == nil {
				hasMore = extraMore
				for _, it := range extra {
					lastScanned = it
					hasLast = true
					if textMatch(it.Title) || textMatch(it.Description) {
						continue
					}
					items = append(items, it)
					if len(items) >= cp.Limit {
						hasMore = true
						break
					}
				}
			}
		}
		var nextCursor string
		if hasMore && hasLast {
			if tok, encErr := transport.EncodeCursor(feedCursor{U: lastScanned.UploadedAt, V: lastScanned.VideoID}); encErr == nil {
				nextCursor = tok
			}
		}
		h.Responder.OK(w, r, h.hydrate(r.Context(), items), &transport.Meta{
			Page: &transport.PageMeta{
				PageSize:   cp.Limit,
				HasMore:    hasMore,
				NextCursor: nextCursor,
			},
		})
		return
	}

	raw, total, err := h.Videos.PageByAuthorsFiltered(r.Context(), authors, excludedTags, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	items := filterFeedText(raw, textMatch)
	hasMore := int64(pg.Page*pg.PageSize) < total
	// Backfill at most 1 extra page when post-query text filtering removes items.
	if textMatch != nil && len(items) < pg.PageSize && hasMore {
		if extra, _, extraErr := h.Videos.PageByAuthorsFiltered(r.Context(), authors, excludedTags, pg.Page+1, pg.PageSize); extraErr == nil {
			for _, it := range extra {
				if textMatch(it.Title) || textMatch(it.Description) {
					continue
				}
				items = append(items, it)
				if len(items) >= pg.PageSize {
					break
				}
			}
		}
	}
	h.Responder.OK(w, r, h.hydrate(r.Context(), items), &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  hasMore,
		},
	})
}
