package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/config"
)

const (
	maxWatermarkItemIDRunes = 128
	unreadScanBatchSize     = 100
	maxUnreadScanRounds     = 20
)

func (h Handlers) putWatermark(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if h.Store == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	var req UpdateWatermarkRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	rawKind := strings.TrimSpace(req.Kind)
	if rawKind == "" {
		rawKind = api.KindAll
	}
	normKind, ok := api.NormalizeKind(rawKind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_kind")
		return
	}
	lastItemID := strings.TrimSpace(req.LastItemID)
	if req.LastReadAt < 0 || utf8.RuneCountInString(lastItemID) > maxWatermarkItemIDRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_input")
		return
	}
	nowMs := clock.Now(h.Clock).UnixMilli()
	lastReadAt := req.LastReadAt
	if lastReadAt == 0 {
		lastReadAt = nowMs
	}
	saved, err := h.Store.UpsertWatermark(r.Context(), p.AccountID, normKind, lastReadAt, lastItemID, nowMs)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	h.Responder.OK(w, r, FeedWatermarkData{
		Kind:       saved.Kind,
		LastReadAt: saved.LastReadAt,
		LastItemID: saved.LastItemID,
		UpdatedAt:  formatMillis(saved.UpdatedAt),
	})
}

func (h Handlers) getUnreadCount(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	rawKind := strings.TrimSpace(q.Get("kind"))
	if rawKind == "" {
		rawKind = api.KindAll
	}
	normKind, ok := api.NormalizeKind(rawKind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_kind")
		return
	}

	var lastReadAt int64
	if h.Store != nil {
		wm, found, err := h.Store.GetWatermark(r.Context(), p.AccountID, normKind)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		if found {
			lastReadAt = wm.LastReadAt
		}
	}

	groupID := strings.TrimSpace(q.Get("groupId"))
	authors, resolved := h.resolveAuthors(w, r, p, groupID)
	if !resolved {
		return
	}
	authors, policy := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	if len(authors) == 0 {
		h.Responder.OK(w, r, FeedUnreadCountData{
			Kind:        normKind,
			UnreadCount: 0,
			Capped:      false,
			LastReadAt:  lastReadAt,
		})
		return
	}

	cfg := config.Load(r.Context(), h.RuntimeCfg)
	maxUnread := cfg.MaxUnreadCount
	if maxUnread < 1 {
		maxUnread = config.DefaultMaxUnreadCount
	}

	count, capped, err := h.countUnreadDelta(r.Context(), p.AccountID, authors, groupID != "", policy, normKind, lastReadAt, maxUnread)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	h.Responder.OK(w, r, FeedUnreadCountData{
		Kind:        normKind,
		UnreadCount: count,
		Capped:      capped,
		LastReadAt:  lastReadAt,
	})
}

type unreadCollector struct {
	limit      int
	seenKeys   map[string]int
	unique     int
	capped     bool
	lastReadAt int64
}

func newUnreadCollector(limit int, lastReadAt int64) *unreadCollector {
	return &unreadCollector{
		limit:      limit,
		seenKeys:   make(map[string]int, min(limit+1, 256)),
		lastReadAt: lastReadAt,
	}
}

func (c *unreadCollector) add(e mergedEntry) bool {
	if c.capped {
		return false
	}
	if e.t <= c.lastReadAt {
		return false
	}
	k1, k2 := entryDedupKeys(e)
	if _, dup := c.seenKeys[k1]; dup {
		if k2 != "" {
			c.seenKeys[k2] = 1
		}
		return true
	}
	if k2 != "" {
		if _, dup := c.seenKeys[k2]; dup {
			c.seenKeys[k1] = 1
			return true
		}
	}
	c.unique++
	c.seenKeys[k1] = 1
	if k2 != "" {
		c.seenKeys[k2] = 1
	}
	if c.unique > c.limit {
		c.capped = true
		return false
	}
	return true
}

func (h Handlers) countUnreadDelta(
	ctx context.Context,
	viewerAccountID string,
	authors []string,
	isGroupSubset bool,
	policy resolvedBlockPolicy,
	normKind string,
	lastReadAt int64,
	maxUnread int,
) (int, bool, error) {
	col := newUnreadCollector(maxUnread, lastReadAt)
	nowMs := clock.Now(h.Clock).UnixMilli()
	excludedTags := policy.excludedTagIDs
	textMatch := policy.textMatch
	pullAuthors := h.resolvePullAuthors(ctx, authors)
	hasVideoSource := h.sourceCoversKind(api.KindVideo)
	hasMomentSource := h.sourceCoversKind(api.KindMoment)
	allowedAuthors := make(map[string]struct{}, len(authors))
	for _, a := range authors {
		allowedAuthors[a] = struct{}{}
	}
	var inboxAuthors []string
	if isGroupSubset {
		inboxAuthors = authors
	}
	batchSize := min(maxUnread+1, unreadScanBatchSize)
	if batchSize < 1 {
		batchSize = 1
	}

	// 1. Scan write-fanout feed-inbox strictly newer than lastReadAt (recipient-only unless group subset).
	if h.Store != nil {
		var beforeT int64
		var beforeMergeID string
		hasCursor := false
		for round := 0; round < maxUnreadScanRounds && !col.capped; round++ {
			rows, hasMore, err := h.Store.ListInbox(ctx, api.InboxQuery{
				RecipientAccountID: viewerAccountID,
				AuthorAccountIDs:   inboxAuthors,
				Kind:               normKind,
				BeforeCreatedAt:    beforeT,
				BeforeMergeID:      beforeMergeID,
				HasCursor:          hasCursor,
				AfterCreatedAt:     lastReadAt,
				Limit:              batchSize,
				Now:                nowMs,
			})
			if err != nil {
				return 0, false, err
			}
			if len(rows) == 0 {
				break
			}
			stop := false
			for _, it := range rows {
				if it.CreatedAt <= lastReadAt {
					stop = true
					break
				}
				if _, ok := allowedAuthors[it.AuthorAccountID]; !ok || feedItemBlocked(it, policy) {
					continue
				}
				if !col.add(entryFromFeedItem(it)) && col.capped {
					stop = true
					break
				}
			}
			if stop || !hasMore {
				break
			}
			last := rows[len(rows)-1]
			beforeT = last.CreatedAt
			beforeMergeID = api.MergeID(last)
			hasCursor = true
		}
	}

	// 2. Scan registered feed.sources@1 streams ONLY for celebrity or unpushed legacy authors.
	if h.Sources != nil && len(pullAuthors) > 0 && !col.capped {
		var targets []content.FeedSource
		if normKind == api.KindAll {
			targets = h.Sources.All()
		} else if src, ok := h.Sources.Get(normKind); ok {
			targets = []content.FeedSource{src}
		}
		for _, src := range targets {
			if src.ListFeed == nil || col.capped {
				continue
			}
			var beforeT int64
			var beforeID string
			hasCursor := false
			for round := 0; round < maxUnreadScanRounds && !col.capped; round++ {
				rows, hasMore, err := src.ListFeed(ctx, content.FeedQuery{
					AuthorAccountIDs: pullAuthors,
					ViewerAccountID:  viewerAccountID,
					BeforeCreatedAt:  beforeT,
					BeforeID:         beforeID,
					HasCursor:        hasCursor,
					Limit:            batchSize,
				})
				if err != nil {
					return 0, false, err
				}
				if len(rows) == 0 {
					break
				}
				stop := false
				for _, it := range rows {
					if it.Kind == "" {
						it.Kind = src.Kind
					}
					if it.CreatedAt <= lastReadAt {
						stop = true
						break
					}
					if feedItemBlocked(it, policy) {
						continue
					}
					if !col.add(entryFromFeedItem(it)) && col.capped {
						stop = true
						break
					}
				}
				if stop || !hasMore {
					break
				}
				last := rows[len(rows)-1]
				beforeT = last.CreatedAt
				beforeID = last.ID
				if src.Kind == api.KindVideo {
					if vid := api.ExtractInt64(last.Extra, "videoId"); vid > 0 {
						beforeID = strconv.FormatInt(vid, 10)
					}
				}
				hasCursor = true
			}
		}
	}

	// 3. Scan legacy videos.author-feed@1 stream ONLY when feed.sources@1 does not already cover "video".
	if h.Videos != nil && !hasVideoSource && len(pullAuthors) > 0 && !col.capped && (normKind == api.KindAll || normKind == api.KindVideo) {
		var beforeU, beforeV int64
		hasCursor := false
		for round := 0; round < maxUnreadScanRounds && !col.capped; round++ {
			rows, hasMore, err := h.Videos.CursorByAuthors(ctx, pullAuthors, excludedTags, beforeU, beforeV, hasCursor, batchSize)
			if err != nil {
				return 0, false, err
			}
			if len(rows) == 0 {
				break
			}
			stop := false
			for _, it := range rows {
				if it.UploadedAt <= lastReadAt {
					stop = true
					break
				}
				if textMatch != nil && (textMatch(it.Title) || textMatch(it.Description)) {
					continue
				}
				if !col.add(entryFromVideo(it)) && col.capped {
					stop = true
					break
				}
			}
			if stop || !hasMore {
				break
			}
			last := rows[len(rows)-1]
			beforeU = last.UploadedAt
			beforeV = last.VideoID
			hasCursor = true
		}
	}

	// 4. Scan legacy moments.author-feed@1 stream ONLY when feed.sources@1 does not already cover "moment".
	if h.Moments != nil && !hasMomentSource && len(pullAuthors) > 0 && !col.capped && (normKind == api.KindAll || normKind == api.KindMoment) {
		var beforeT int64
		var beforeID string
		for round := 0; round < maxUnreadScanRounds && !col.capped; round++ {
			rows, hasMore, err := h.Moments.CursorByAuthors(ctx, viewerAccountID, pullAuthors, beforeT, beforeID, batchSize)
			if err != nil {
				return 0, false, err
			}
			if len(rows) == 0 {
				break
			}
			stop := false
			for _, it := range rows {
				if it.CreatedAt <= lastReadAt {
					stop = true
					break
				}
				if textMatch != nil && (textMatch(it.Title) || textMatch(it.Body)) {
					continue
				}
				if !col.add(entryFromMoment(it)) && col.capped {
					stop = true
					break
				}
			}
			if stop || !hasMore {
				break
			}
			last := rows[len(rows)-1]
			beforeT = last.CreatedAt
			beforeID = last.MomentID
		}
	}

	if col.capped {
		return maxUnread, true, nil
	}
	return col.unique, false, nil
}
