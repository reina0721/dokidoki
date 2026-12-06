package httpapi

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/locales"
)

const (
	feedKindVideos  = "videos"
	feedKindMoments = "moments"
	feedKindAll     = "all"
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

// MomentFeedItem structurally matches moments.author-feed@1.0.0.
type MomentFeedItem = struct {
	MomentID        string
	AuthorAccountID string
	AuthorUID       int64
	Kind            string
	Title           string
	Body            string
	CoverURL        string
	MediaCount      int
	Visibility      string
	RepostCount     int64
	CommentCount    int64
	CreatedAt       int64
}

// MomentAuthorFeed structurally matches moments.author-feed@1.0.0.
type MomentAuthorFeed interface {
	CursorByAuthors(ctx context.Context, viewerAccountID string, authorAccountIDs []string, beforeTime int64, beforeID string, limit int) ([]MomentFeedItem, bool, error)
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

type unifiedCursor struct {
	T  int64  `json:"t"`
	ID string `json:"id"`
}

type mergedEntry struct {
	t      int64
	id     string
	video  *AuthorFeedItem
	moment *MomentFeedItem
}

func videoMergeID(videoID int64) string {
	if videoID < 0 {
		videoID = 0
	}
	return fmt.Sprintf("v:%020d", videoID)
}

func momentMergeID(momentID string) string {
	return "m:" + momentID
}

func compareMerged(a, b mergedEntry) int {
	if a.t != b.t {
		if a.t > b.t {
			return -1
		}
		return 1
	}
	if a.id != b.id {
		if a.id > b.id {
			return -1
		}
		return 1
	}
	return 0
}

func afterUnifiedCursor(t int64, id string, cur unifiedCursor) bool {
	return t < cur.T || (t == cur.T && id < cur.ID)
}

type Handlers struct {
	Following FollowingAuthors
	Groups    GroupAuthors
	Videos    AuthorVideos
	Moments   MomentAuthorFeed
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

func filterMomentText(items []MomentFeedItem, match func(string) bool) []MomentFeedItem {
	if match == nil || len(items) == 0 {
		return items
	}
	kept := make([]MomentFeedItem, 0, len(items))
	for _, it := range items {
		if match(it.Title) || match(it.Body) {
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

func (h Handlers) fetchProfiles(ctx context.Context, authorIDs []string) map[string]ProfileCard {
	if h.Profiles == nil || len(authorIDs) == 0 {
		return nil
	}
	cards, err := h.Profiles.BatchByAccountIDs(ctx, authorIDs)
	if err != nil {
		return nil
	}
	return cards
}

func toVideoDTO(it AuthorFeedItem, profiles map[string]ProfileCard) FeedVideoData {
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
	return card
}

func toMomentDTO(it MomentFeedItem, profiles map[string]ProfileCard) FeedMomentData {
	card := FeedMomentData{
		MomentID:     it.MomentID,
		AuthorUID:    it.AuthorUID,
		Kind:         it.Kind,
		Title:        it.Title,
		Body:         it.Body,
		CoverURL:     it.CoverURL,
		MediaCount:   it.MediaCount,
		Visibility:   it.Visibility,
		RepostCount:  it.RepostCount,
		CommentCount: it.CommentCount,
		CreatedAt:    formatMillis(it.CreatedAt),
	}
	if prof, ok := profiles[it.AuthorAccountID]; ok {
		card.AuthorUsername = prof.Username
		card.AuthorNickname = prof.Nickname
		card.AuthorAvatar = prof.Avatar
		if card.AuthorUID == 0 {
			card.AuthorUID = prof.UID
		}
	}
	return card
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
	profiles := h.fetchProfiles(ctx, authorIDs)
	out := make([]FeedVideoData, 0, len(items))
	for _, it := range items {
		out = append(out, toVideoDTO(it, profiles))
	}
	return out
}

func (h Handlers) hydrateMoments(ctx context.Context, items []MomentFeedItem) []FeedMomentData {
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
	profiles := h.fetchProfiles(ctx, authorIDs)
	out := make([]FeedMomentData, 0, len(items))
	for _, it := range items {
		out = append(out, toMomentDTO(it, profiles))
	}
	return out
}

func (h Handlers) hydrateMerged(ctx context.Context, entries []mergedEntry) []UnifiedFeedItem {
	seen := make(map[string]struct{}, len(entries))
	authorIDs := make([]string, 0, len(entries))
	for _, e := range entries {
		var authorID string
		if e.video != nil {
			authorID = e.video.AuthorAccountID
		} else if e.moment != nil {
			authorID = e.moment.AuthorAccountID
		}
		if authorID != "" {
			if _, ok := seen[authorID]; !ok {
				seen[authorID] = struct{}{}
				authorIDs = append(authorIDs, authorID)
			}
		}
	}
	profiles := h.fetchProfiles(ctx, authorIDs)
	out := make([]UnifiedFeedItem, 0, len(entries))
	for _, e := range entries {
		if e.video != nil {
			v := toVideoDTO(*e.video, profiles)
			out = append(out, UnifiedFeedItem{
				ItemType:  "video",
				ID:        e.id,
				CreatedAt: formatMillis(e.t),
				Video:     &v,
			})
		} else if e.moment != nil {
			m := toMomentDTO(*e.moment, profiles)
			out = append(out, UnifiedFeedItem{
				ItemType:  "moment",
				ID:        e.id,
				CreatedAt: formatMillis(e.t),
				Moment:    &m,
			})
		}
	}
	return out
}

func (h Handlers) resolveAuthors(w http.ResponseWriter, r *http.Request, p access.Principal, groupID string) ([]string, bool) {
	if groupID != "" {
		if h.Groups == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return nil, false
		}
		authors, err := h.Groups.GroupAuthors(r.Context(), p.AccountID, groupID)
		if err != nil {
			var nf interface{ NotFound() bool }
			if errors.As(err, &nf) && nf.NotFound() {
				h.writeErr(w, r, http.StatusNotFound, "feed.group_not_found")
				return nil, false
			}
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return nil, false
		}
		return authors, true
	}
	if h.Following == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return nil, false
	}
	authors, err := h.Following.FollowingAuthors(r.Context(), p.AccountID)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return nil, false
	}
	return authors, true
}

func (h Handlers) getFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind == "" {
		kind = feedKindVideos
	}
	switch kind {
	case feedKindVideos:
		h.getVideosFeed(w, r, p)
	case feedKindMoments:
		h.getMomentsFeed(w, r, p)
	case feedKindAll:
		h.getUnifiedFeed(w, r, p)
	default:
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_kind")
	}
}

func (h Handlers) getVideosFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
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

	authors, ok := h.resolveAuthors(w, r, p, strings.TrimSpace(q.Get("groupId")))
	if !ok {
		return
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

func (h Handlers) getMomentsFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
	q := r.URL.Query()
	cp, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
		return
	}
	var cur unifiedCursor
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.T < 0 || strings.TrimSpace(cur.ID) == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
			return
		}
		cur.ID = strings.TrimSpace(cur.ID)
	}

	authors, ok := h.resolveAuthors(w, r, p, strings.TrimSpace(q.Get("groupId")))
	if !ok {
		return
	}
	authors, _, textMatch := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	if len(authors) == 0 || h.Moments == nil {
		h.Responder.OK(w, r, []FeedMomentData{}, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
		})
		return
	}

	raw, hasMore, err := h.Moments.CursorByAuthors(r.Context(), p.AccountID, authors, cur.T, cur.ID, cp.Limit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}
	var lastScanned MomentFeedItem
	hasLast := len(raw) > 0
	if hasLast {
		lastScanned = raw[len(raw)-1]
	}
	items := filterMomentText(raw, textMatch)
	if textMatch != nil && len(items) < cp.Limit && hasMore && hasLast {
		extra, extraMore, extraErr := h.Moments.CursorByAuthors(r.Context(), p.AccountID, authors, lastScanned.CreatedAt, lastScanned.MomentID, cp.Limit)
		if extraErr == nil {
			hasMore = extraMore
			for _, it := range extra {
				lastScanned = it
				hasLast = true
				if textMatch(it.Title) || textMatch(it.Body) {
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
		if tok, encErr := transport.EncodeCursor(unifiedCursor{T: lastScanned.CreatedAt, ID: lastScanned.MomentID}); encErr == nil {
			nextCursor = tok
		}
	}
	h.Responder.OK(w, r, h.hydrateMoments(r.Context(), items), &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}

func (h Handlers) getUnifiedFeed(w http.ResponseWriter, r *http.Request, p access.Principal) {
	q := r.URL.Query()
	cp, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
		return
	}
	var (
		cur            unifiedCursor
		hasCursor      bool
		curVideoID     int64
		curIsVideo     bool
		curMomentID    string
		curIsMoment    bool
	)
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.T < 0 || strings.TrimSpace(cur.ID) == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
			return
		}
		cur.ID = strings.TrimSpace(cur.ID)
		switch {
		case strings.HasPrefix(cur.ID, "v:"):
			vid, parseErr := strconv.ParseInt(strings.TrimPrefix(cur.ID, "v:"), 10, 64)
			if parseErr != nil || vid < 0 {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
				return
			}
			curVideoID = vid
			curIsVideo = true
		case strings.HasPrefix(cur.ID, "m:"):
			mid := strings.TrimSpace(strings.TrimPrefix(cur.ID, "m:"))
			if mid == "" {
				h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
				return
			}
			curMomentID = mid
			curIsMoment = true
		default:
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
			return
		}
		hasCursor = true
	}

	authors, ok := h.resolveAuthors(w, r, p, strings.TrimSpace(q.Get("groupId")))
	if !ok {
		return
	}
	authors, excludedTags, textMatch := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	if len(authors) == 0 {
		h.Responder.OK(w, r, []UnifiedFeedItem{}, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
		})
		return
	}
	if h.Videos == nil && h.Moments == nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}

	fetchLimit := cp.Limit + 1

	// 1. Fetch video stream strictly positioned after cursor.
	var (
		vEntries []mergedEntry
		vMore    bool
	)
	if h.Videos != nil {
		var beforeU, beforeV int64
		if hasCursor {
			beforeU = cur.T
			if curIsVideo {
				beforeV = curVideoID
			} else {
				// All videos at cur.T sort before all moments at cur.T; videoId < 0 yields strictly uploadDate < cur.T.
				beforeV = 0
			}
		}
		vRaw, more, err := h.Videos.CursorByAuthors(r.Context(), authors, excludedTags, beforeU, beforeV, hasCursor, fetchLimit)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		vMore = more
		var vLast AuthorFeedItem
		vHasLast := len(vRaw) > 0
		if vHasLast {
			vLast = vRaw[len(vRaw)-1]
		}
		vKept := filterFeedText(vRaw, textMatch)
		if textMatch != nil && len(vKept) < fetchLimit && vMore && vHasLast {
			extra, extraMore, extraErr := h.Videos.CursorByAuthors(r.Context(), authors, excludedTags, vLast.UploadedAt, vLast.VideoID, true, fetchLimit)
			if extraErr == nil {
				vMore = extraMore
				for _, it := range extra {
					if textMatch(it.Title) || textMatch(it.Description) {
						continue
					}
					vKept = append(vKept, it)
					if len(vKept) >= fetchLimit {
						vMore = true
						break
					}
				}
			}
		}
		vEntries = make([]mergedEntry, 0, len(vKept))
		for i := range vKept {
			it := vKept[i]
			mid := videoMergeID(it.VideoID)
			if hasCursor && !afterUnifiedCursor(it.UploadedAt, mid, cur) {
				continue
			}
			vEntries = append(vEntries, mergedEntry{t: it.UploadedAt, id: mid, video: &it})
		}
		slices.SortFunc(vEntries, compareMerged)
	}

	// 2. Fetch moment stream strictly positioned after cursor.
	var (
		mEntries []mergedEntry
		mMore    bool
	)
	if h.Moments != nil {
		var beforeT int64
		var beforeID string
		if hasCursor {
			if curIsMoment {
				beforeT = cur.T
				beforeID = curMomentID
			} else {
				// All moments at cur.T sort strictly after any video at cur.T; createdAt < cur.T+1 includes cur.T.
				beforeT = cur.T
				if beforeT < math.MaxInt64 {
					beforeT++
				}
			}
		}
		mRaw, more, err := h.Moments.CursorByAuthors(r.Context(), p.AccountID, authors, beforeT, beforeID, fetchLimit)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		mMore = more
		var mLast MomentFeedItem
		mHasLast := len(mRaw) > 0
		if mHasLast {
			mLast = mRaw[len(mRaw)-1]
		}
		mKept := filterMomentText(mRaw, textMatch)
		if textMatch != nil && len(mKept) < fetchLimit && mMore && mHasLast {
			extra, extraMore, extraErr := h.Moments.CursorByAuthors(r.Context(), p.AccountID, authors, mLast.CreatedAt, mLast.MomentID, fetchLimit)
			if extraErr == nil {
				mMore = extraMore
				for _, it := range extra {
					if textMatch(it.Title) || textMatch(it.Body) {
						continue
					}
					mKept = append(mKept, it)
					if len(mKept) >= fetchLimit {
						mMore = true
						break
					}
				}
			}
		}
		mEntries = make([]mergedEntry, 0, len(mKept))
		for i := range mKept {
			it := mKept[i]
			mid := momentMergeID(it.MomentID)
			if hasCursor && !afterUnifiedCursor(it.CreatedAt, mid, cur) {
				continue
			}
			mEntries = append(mEntries, mergedEntry{t: it.CreatedAt, id: mid, moment: &it})
		}
		slices.SortFunc(mEntries, compareMerged)
	}

	// 3. O(limit) 2-way merge sorted by (createdAt DESC, id DESC).
	merged := make([]mergedEntry, 0, cp.Limit)
	vi, mi := 0, 0
	for len(merged) < cp.Limit && (vi < len(vEntries) || mi < len(mEntries)) {
		switch {
		case vi >= len(vEntries):
			merged = append(merged, mEntries[mi])
			mi++
		case mi >= len(mEntries):
			merged = append(merged, vEntries[vi])
			vi++
		case compareMerged(vEntries[vi], mEntries[mi]) <= 0:
			merged = append(merged, vEntries[vi])
			vi++
		default:
			merged = append(merged, mEntries[mi])
			mi++
		}
	}

	hasMore := vi < len(vEntries) || vMore || mi < len(mEntries) || mMore
	var nextCursor string
	if hasMore && len(merged) > 0 {
		last := merged[len(merged)-1]
		if tok, encErr := transport.EncodeCursor(unifiedCursor{T: last.t, ID: last.id}); encErr == nil {
			nextCursor = tok
		}
	}

	h.Responder.OK(w, r, h.hydrateMerged(r.Context(), merged), &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}
