package httpapi

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/config"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/locales"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/registry"
	"golang.org/x/sync/errgroup"
)

type Guard interface {
	RequireSession(func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc
}

type FollowingAuthors interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}

// AuthorFollowerCounter is an optional narrow port for classifying pull-mode celebrity authors
// (followers >= CelebrityFollowerThreshold) vs pushed non-celebrity inbox authors.
type AuthorFollowerCounter interface {
	BatchFollowerCounts(ctx context.Context, accountIDs []string) (map[string]int64, error)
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

type ProfileCard = domain.ProfileCard

type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// AliasReader structurally matches relationships.aliases@1.0.0.
type AliasReader interface {
	BatchAliases(ctx context.Context, viewerAccountID string, targetAccountIDs []string) (map[string]string, error)
}

type BlockRuleSet = domain.BlockRuleSet

type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.0.0.
type ResolvedTagCard = domain.ResolvedTagCard

// TagResolver structurally matches tags.resolve@1.0.0.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// PromotionRequest structurally matches promotions.feed-injector@1.0.0.
type PromotionRequest = domain.PromotionRequest

// PromotedSlot structurally matches promotions.feed-injector@1.0.0.
type PromotedSlot = domain.PromotedSlot

// FeedPromotionInjector structurally matches promotions.feed-injector@1.0.0.
type FeedPromotionInjector interface {
	SelectSlots(ctx context.Context, req PromotionRequest) ([]PromotedSlot, error)
}

type complianceEvaluator interface {
	EvaluateCompliance(ctx context.Context, principal *access.Principal, contentRating string, youthApproved bool) (access.ComplianceDecision, error)
}

type feedCursor struct {
	U int64 `json:"u"`
	V int64 `json:"v"`
}

type unifiedCursor struct {
	T  int64  `json:"t"`
	ID string `json:"id"`
}

type Handlers struct {
	Following      FollowingAuthors
	FollowerCounts AuthorFollowerCounter
	Groups         GroupAuthors
	Videos         AuthorVideos
	Moments        MomentAuthorFeed
	Sources        *registry.Registry
	Store          api.Store
	Profiles       ProfileCards
	Aliases        AliasReader
	Blocking       ContentPolicy
	Tags           TagResolver
	Promotions     FeedPromotionInjector
	Entitlements   entitlement.Evaluator
	RuntimeCfg     runtimecfg.Reader
	Clock          clock.Source
	Guard          Guard
	Responder      transport.Responder
}

func (h Handlers) Register(routes transport.Routes) error {
	for _, rt := range []transport.Route{
		{
			ID:             "GET /api/v1/feed",
			Method:         http.MethodGet,
			Path:           "/api/v1/feed",
			OperationOwner: "feed",
			OperationName:  "GET /api/v1/feed",
			PATScope:       "feed:read",
			Handle:         h.Guard.RequireSession(h.getFeed),
		},
		{
			ID:             "PUT /api/v1/feed/watermark",
			Method:         http.MethodPut,
			Path:           "/api/v1/feed/watermark",
			OperationOwner: "feed",
			OperationName:  "PUT /api/v1/feed/watermark",
			Handle:         h.Guard.RequireSession(h.putWatermark),
		},
		{
			ID:             "GET /api/v1/feed/unread-count",
			Method:         http.MethodGet,
			Path:           "/api/v1/feed/unread-count",
			OperationOwner: "feed",
			OperationName:  "GET /api/v1/feed/unread-count",
			PATScope:       "feed:read",
			Handle:         h.Guard.RequireSession(h.getUnreadCount),
		},
	} {
		if err := routes.AddRoute(rt); err != nil {
			return err
		}
	}
	return nil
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

func (h Handlers) resolveBlockPolicy(ctx context.Context, accountID string, authors []string) ([]string, resolvedBlockPolicy) {
	var policy resolvedBlockPolicy
	if h.Blocking == nil || accountID == "" {
		return authors, policy
	}
	rules, err := h.Blocking.ForAccount(ctx, accountID)
	if err != nil {
		return authors, policy
	}
	if len(rules.Authors) > 0 {
		blocked := make(map[string]struct{}, len(rules.Authors))
		for _, a := range rules.Authors {
			if a == nil {
				continue
			}
			if trimmed := strings.TrimSpace(*a); trimmed != "" {
				if _, dup := blocked[trimmed]; !dup {
					blocked[trimmed] = struct{}{}
					policy.blockedAuthors = append(policy.blockedAuthors, trimmed)
				}
			}
		}
		if len(blocked) > 0 && len(authors) > 0 {
			filtered := make([]string, 0, len(authors))
			for _, id := range authors {
				if _, skip := blocked[id]; !skip {
					filtered = append(filtered, id)
				}
			}
			authors = filtered
		}
	}
	if len(rules.Tags) > 0 {
		rawTagIDs := make([]int64, 0, len(rules.Tags))
		tagIDSet := make(map[int64]struct{}, len(rules.Tags))
		for _, t := range rules.Tags {
			if !math.IsNaN(t) && !math.IsInf(t, 0) && t > 0 && t == math.Trunc(t) {
				tid := int64(t)
				if _, dup := tagIDSet[tid]; !dup {
					tagIDSet[tid] = struct{}{}
					rawTagIDs = append(rawTagIDs, tid)
				}
			}
		}
		if len(rawTagIDs) > 0 {
			expandedIDs := slices.Clone(rawTagIDs)
			if h.Tags != nil {
				if expanded, expErr := h.Tags.ExpandQueryIDs(ctx, rawTagIDs, true); expErr == nil && len(expanded) > 0 {
					for _, tid := range expanded {
						if tid <= 0 {
							continue
						}
						if _, dup := tagIDSet[tid]; !dup {
							tagIDSet[tid] = struct{}{}
							expandedIDs = append(expandedIDs, tid)
						}
					}
				}
			}
			termSet := make(map[string]struct{})
			tokenSeen := make(map[string]struct{}, len(expandedIDs)*2)
			tokens := make([]string, 0, len(expandedIDs)*2)
			addToken := func(tok string) {
				tok = strings.TrimSpace(tok)
				if tok == "" {
					return
				}
				lower := strings.ToLower(tok)
				if _, dup := tokenSeen[lower]; !dup {
					tokenSeen[lower] = struct{}{}
					tokens = append(tokens, tok)
				}
			}
			if h.Tags != nil {
				if cards, cardErr := h.Tags.BatchCardsLocalized(ctx, expandedIDs, transport.AcceptedLocales(ctx)); cardErr == nil {
					for _, card := range cards {
						if card.CanonicalTagID > 0 {
							if _, dup := tagIDSet[card.CanonicalTagID]; !dup {
								tagIDSet[card.CanonicalTagID] = struct{}{}
								expandedIDs = append(expandedIDs, card.CanonicalTagID)
							}
						}
						if name := strings.TrimSpace(card.DisplayName); name != "" {
							termSet[strings.ToLower(name)] = struct{}{}
							addToken(name)
						}
					}
				}
			}
			for _, tid := range expandedIDs {
				addToken(strconv.FormatInt(tid, 10))
			}
			policy.excludedTagIDs = expandedIDs
			policy.blockedTagIDSet = tagIDSet
			if len(termSet) > 0 {
				policy.blockedTagTermSet = termSet
			}
			policy.blockedTagTokens = tokens
		}
	}
	policy.textMatch, _ = h.Blocking.TextFilter(ctx, accountID)
	return authors, policy
}

func (h Handlers) isViewerVIP(ctx context.Context, viewerAccountID string) bool {
	if h.Entitlements == nil || viewerAccountID == "" {
		return false
	}
	pol, err := h.Entitlements.GetPlaybackPolicy(ctx, viewerAccountID, "", "")
	if err != nil {
		return false
	}
	return pol.IsVIP
}

func (h Handlers) isYouthMode(ctx context.Context, p access.Principal) bool {
	youthOnly := p.YouthMode
	if cg, ok := h.Guard.(complianceEvaluator); ok {
		if dec, err := cg.EvaluateCompliance(ctx, &p, access.RatingAll, true); err == nil && dec.YouthOnly {
			youthOnly = true
		}
	}
	return youthOnly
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

func toVideoDTO(it AuthorFeedItem, profiles map[string]ProfileCard, aliases map[string]string) FeedVideoData {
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
	if alias, ok := aliases[it.AuthorAccountID]; ok && alias != "" {
		card.UploaderAlias = alias
	}
	return card
}

func toMomentDTO(it MomentFeedItem, profiles map[string]ProfileCard, aliases map[string]string) FeedMomentData {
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
	if alias, ok := aliases[it.AuthorAccountID]; ok && alias != "" {
		card.AuthorAlias = alias
	}
	return card
}

func (h Handlers) fetchProfilesAndAliases(ctx context.Context, viewerAccountID string, authorIDs []string) (map[string]ProfileCard, map[string]string) {
	if len(authorIDs) == 0 {
		return nil, nil
	}
	if h.Aliases == nil || viewerAccountID == "" {
		return h.fetchProfiles(ctx, authorIDs), nil
	}
	if h.Profiles == nil {
		return nil, h.fetchAliases(ctx, viewerAccountID, authorIDs)
	}
	var (
		profiles map[string]ProfileCard
		aliases  map[string]string
	)
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		profiles = h.fetchProfiles(gCtx, authorIDs)
		return nil
	})
	g.Go(func() error {
		aliases = h.fetchAliases(gCtx, viewerAccountID, authorIDs)
		return nil
	})
	_ = g.Wait()
	return profiles, aliases
}

func (h Handlers) hydrate(ctx context.Context, viewerAccountID string, items []AuthorFeedItem) []FeedVideoData {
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
	profiles, aliases := h.fetchProfilesAndAliases(ctx, viewerAccountID, authorIDs)
	out := make([]FeedVideoData, 0, len(items))
	for _, it := range items {
		out = append(out, toVideoDTO(it, profiles, aliases))
	}
	return out
}

func (h Handlers) hydrateMoments(ctx context.Context, viewerAccountID string, items []MomentFeedItem) []FeedMomentData {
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
	profiles, aliases := h.fetchProfilesAndAliases(ctx, viewerAccountID, authorIDs)
	out := make([]FeedMomentData, 0, len(items))
	for _, it := range items {
		out = append(out, toMomentDTO(it, profiles, aliases))
	}
	return out
}

func (h Handlers) hydrateMerged(ctx context.Context, viewerAccountID string, entries []mergedEntry) []UnifiedFeedItem {
	seen := make(map[string]struct{}, len(entries))
	authorIDs := make([]string, 0, len(entries))
	for _, e := range entries {
		authorID := entryAuthorAccountID(e)
		if authorID != "" {
			if _, ok := seen[authorID]; !ok {
				seen[authorID] = struct{}{}
				authorIDs = append(authorIDs, authorID)
			}
		}
	}
	profiles, aliases := h.fetchProfilesAndAliases(ctx, viewerAccountID, authorIDs)
	out := make([]UnifiedFeedItem, 0, len(entries))
	for _, e := range entries {
		switch {
		case e.video != nil:
			v := toVideoDTO(*e.video, profiles, aliases)
			if e.item != nil && v.Partition == "" {
				v.Partition = e.item.Partition
			}
			out = append(out, UnifiedFeedItem{
				ItemType:  api.KindVideo,
				ID:        e.id,
				CreatedAt: formatMillis(e.t),
				Video:     &v,
			})
		case e.moment != nil:
			m := toMomentDTO(*e.moment, profiles, aliases)
			out = append(out, UnifiedFeedItem{
				ItemType:  api.KindMoment,
				ID:        e.id,
				CreatedAt: formatMillis(e.t),
				Moment:    &m,
			})
		case e.item != nil:
			c := toContentDTO(*e.item, profiles, aliases)
			item := UnifiedFeedItem{
				ItemType:  e.kind,
				ID:        e.id,
				CreatedAt: formatMillis(e.t),
				Content:   &c,
			}
			if e.kind == api.KindVideo {
				v := feedItemToVideoDTO(*e.item, profiles, aliases)
				item.Video = &v
			} else if e.kind == api.KindMoment {
				m := feedItemToMomentDTO(*e.item, profiles, aliases)
				item.Moment = &m
			}
			out = append(out, item)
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
	rawKind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if rawKind == "" {
		h.getVideosFeed(w, r, p)
		return
	}
	canonical, ok := api.NormalizeKind(rawKind)
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_kind")
		return
	}
	switch canonical {
	case api.KindVideo:
		h.getVideosFeed(w, r, p)
	case api.KindMoment:
		h.getMomentsFeed(w, r, p)
	default:
		h.getUnifiedFeed(w, r, p, canonical)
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
	authors, policy := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	excludedTags, textMatch := policy.excludedTagIDs, policy.textMatch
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

	_, hasVideoSrc := h.Sources.Get(api.KindVideo)
	if h.Videos == nil {
		if !hasVideoSrc && h.Store == nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		// Fallback to passive feed.sources@1 ("video") + feed-inbox when legacy videos.author-feed@1 is absent.
		limit := cp.Limit
		if !cursorMode {
			limit = pg.PageSize
		}
		var parsedCur parsedUnifiedCursor
		if hasCursor {
			parsedCur = parsedUnifiedCursor{
				T:                 cur.U,
				ID:                videoMergeID(cur.V),
				Prefix:            "v:",
				RawID:             videoMergeID(cur.V)[2:],
				VideoID:           cur.V,
				HasNumericVideoID: true,
			}
		}
		isGroupSubset := strings.TrimSpace(q.Get("groupId")) != ""
		entries, hasMore, err := h.collectMergedStreams(r.Context(), p.AccountID, authors, isGroupSubset, policy, api.KindVideo, parsedCur, hasCursor, limit+1)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		if len(entries) > limit {
			entries = entries[:limit]
			hasMore = true
		}
		seenAuthors := make(map[string]struct{}, len(entries))
		authorIDs := make([]string, 0, len(entries))
		for _, e := range entries {
			if a := entryAuthorAccountID(e); a != "" {
				if _, dup := seenAuthors[a]; !dup {
					seenAuthors[a] = struct{}{}
					authorIDs = append(authorIDs, a)
				}
			}
		}
		profiles, aliases := h.fetchProfilesAndAliases(r.Context(), p.AccountID, authorIDs)
		out := make([]FeedVideoData, 0, len(entries))
		for _, e := range entries {
			if e.item != nil {
				out = append(out, feedItemToVideoDTO(*e.item, profiles, aliases))
			}
		}
		var nextCursor string
		if hasMore && len(out) > 0 {
			last := entries[len(entries)-1]
			lastVID := out[len(out)-1].VideoID
			if tok, encErr := transport.EncodeCursor(feedCursor{U: last.t, V: lastVID}); encErr == nil {
				nextCursor = tok
			}
		}
		h.Responder.OK(w, r, out, &transport.Meta{
			Page: &transport.PageMeta{PageSize: limit, HasMore: hasMore, NextCursor: nextCursor},
		})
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
		h.Responder.OK(w, r, h.hydrate(r.Context(), p.AccountID, items), &transport.Meta{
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
	h.Responder.OK(w, r, h.hydrate(r.Context(), p.AccountID, items), &transport.Meta{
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
	hasCursor := false
	if cp.Cursor != "" {
		if err := transport.DecodeCursor(cp.Cursor, &cur); err != nil || cur.T < 0 || strings.TrimSpace(cur.ID) == "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
			return
		}
		cur.ID = strings.TrimSpace(cur.ID)
		hasCursor = true
	}

	authors, ok := h.resolveAuthors(w, r, p, strings.TrimSpace(q.Get("groupId")))
	if !ok {
		return
	}
	authors, policy := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	textMatch := policy.textMatch
	_, hasMomentSrc := h.Sources.Get(api.KindMoment)
	if len(authors) == 0 || (h.Moments == nil && !hasMomentSrc && h.Store == nil) {
		h.Responder.OK(w, r, []FeedMomentData{}, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
		})
		return
	}

	if h.Moments == nil {
		var parsedCur parsedUnifiedCursor
		if hasCursor {
			parsedCur = parsedUnifiedCursor{
				T:      cur.T,
				ID:     momentMergeID(cur.ID),
				Prefix: "m:",
				RawID:  cur.ID,
			}
		}
		isGroupSubset := strings.TrimSpace(q.Get("groupId")) != ""
		entries, hasMore, err := h.collectMergedStreams(r.Context(), p.AccountID, authors, isGroupSubset, policy, api.KindMoment, parsedCur, hasCursor, cp.Limit+1)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		if len(entries) > cp.Limit {
			entries = entries[:cp.Limit]
			hasMore = true
		}
		seenAuthors := make(map[string]struct{}, len(entries))
		authorIDs := make([]string, 0, len(entries))
		for _, e := range entries {
			if a := entryAuthorAccountID(e); a != "" {
				if _, dup := seenAuthors[a]; !dup {
					seenAuthors[a] = struct{}{}
					authorIDs = append(authorIDs, a)
				}
			}
		}
		profiles, aliases := h.fetchProfilesAndAliases(r.Context(), p.AccountID, authorIDs)
		out := make([]FeedMomentData, 0, len(entries))
		for _, e := range entries {
			if e.item != nil {
				out = append(out, feedItemToMomentDTO(*e.item, profiles, aliases))
			}
		}
		var nextCursor string
		if hasMore && len(out) > 0 {
			last := entries[len(entries)-1]
			if tok, encErr := transport.EncodeCursor(unifiedCursor{T: last.t, ID: out[len(out)-1].MomentID}); encErr == nil {
				nextCursor = tok
			}
		}
		h.Responder.OK(w, r, out, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: hasMore, NextCursor: nextCursor},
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
	h.Responder.OK(w, r, h.hydrateMoments(r.Context(), p.AccountID, items), &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}

func (h Handlers) getUnifiedFeed(w http.ResponseWriter, r *http.Request, p access.Principal, filterKind string) {
	q := r.URL.Query()
	cp, errs := transport.ParseCursorPage(q, 20, 100)
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_pagination", errs...)
		return
	}
	var (
		cur       parsedUnifiedCursor
		hasCursor bool
	)
	if cp.Cursor != "" {
		parsed, ok := parseUnifiedCursor(cp.Cursor)
		if !ok {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "feed.invalid_cursor")
			return
		}
		cur = parsed
		hasCursor = true
	}

	groupID := strings.TrimSpace(q.Get("groupId"))
	authors, ok := h.resolveAuthors(w, r, p, groupID)
	if !ok {
		return
	}
	authors, policy := h.resolveBlockPolicy(r.Context(), p.AccountID, authors)
	if len(authors) == 0 {
		h.Responder.OK(w, r, []UnifiedFeedItem{}, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
		})
		return
	}

	hasAnySource := h.Videos != nil || h.Moments != nil || h.Store != nil || (h.Sources != nil && len(h.Sources.All()) > 0)
	if !hasAnySource {
		if filterKind == api.KindAll {
			h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
			return
		}
		h.Responder.OK(w, r, []UnifiedFeedItem{}, &transport.Meta{
			Page: &transport.PageMeta{PageSize: cp.Limit, HasMore: false},
		})
		return
	}

	fetchLimit := cp.Limit + 1
	merged, anyStreamMore, err := h.collectMergedStreams(r.Context(), p.AccountID, authors, groupID != "", policy, filterKind, cur, hasCursor, fetchLimit)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "feed.service_unavailable")
		return
	}

	hasMore := len(merged) > cp.Limit || anyStreamMore
	if len(merged) > cp.Limit {
		merged = merged[:cp.Limit]
	}

	// CRITICAL: nextCursor MUST be derived strictly from organic items so injected promos never shift pagination.
	var nextCursor string
	if hasMore && len(merged) > 0 {
		last := merged[len(merged)-1]
		if tok, encErr := transport.EncodeCursor(unifiedCursor{T: last.t, ID: last.id}); encErr == nil {
			nextCursor = tok
		}
	}

	items := h.hydrateMerged(r.Context(), p.AccountID, merged)

	if h.Promotions != nil && len(items) > 0 {
		organicKeys := make([]string, 0, len(merged))
		var excludedKeys []string
		for _, e := range merged {
			key := e.id
			if e.rawID != "" {
				key = e.kind + ":" + e.rawID
			}
			organicKeys = append(organicKeys, key)
			if e.kind == api.KindVideo && e.video != nil && e.video.VideoID > 0 {
				alt := "video:" + strconv.FormatInt(e.video.VideoID, 10)
				if alt != key {
					excludedKeys = append(excludedKeys, alt)
				}
			}
		}
		reqKind := filterKind
		if reqKind == api.KindAll {
			reqKind = ""
		}
		slots, slotErr := h.Promotions.SelectSlots(r.Context(), PromotionRequest{
			Surface:         "following_feed",
			ViewerAccountID: p.AccountID,
			Kind:            reqKind,
			YouthOnly:       h.isYouthMode(r.Context(), p),
			ViewerIsVIP:     h.isViewerVIP(r.Context(), p.AccountID),
			PageLimit:       cp.Limit,
			OrganicKeys:     organicKeys,
			BlockedAuthors:  policy.blockedAuthors,
			BlockedTags:     policy.blockedTagTokens,
			ExcludedKeys:    excludedKeys,
		})
		if slotErr == nil && len(slots) > 0 {
			items = splicePromotedSlots(items, slots)
		}
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			PageSize:   cp.Limit,
			HasMore:    hasMore,
			NextCursor: nextCursor,
		},
	})
}

// resolvePullAuthors narrows pull-fanout authors to celebrity creators
// (followers >= CelebrityFollowerThreshold) and unpushed legacy authors whose follower count is unknown.
func (h Handlers) resolvePullAuthors(ctx context.Context, authors []string) []string {
	if len(authors) == 0 || h.Store == nil {
		return authors
	}
	counter := h.FollowerCounts
	if counter == nil {
		if fc, ok := h.Following.(AuthorFollowerCounter); ok {
			counter = fc
		}
	}
	if counter == nil {
		return authors
	}
	counts, err := counter.BatchFollowerCounts(ctx, authors)
	if err != nil {
		return authors
	}
	cfg := config.Load(ctx, h.RuntimeCfg)
	threshold := int64(cfg.CelebrityFollowerThreshold)
	if threshold <= 0 {
		threshold = config.DefaultCelebrityFollowerThreshold
	}
	pull := make([]string, 0, len(authors))
	for _, id := range authors {
		cnt, known := counts[id]
		if !known || cnt >= threshold {
			pull = append(pull, id)
		}
	}
	return pull
}

func (h Handlers) sourceCoversKind(kind string) bool {
	if h.Sources == nil {
		return false
	}
	src, ok := h.Sources.Get(kind)
	return ok && src.ListFeed != nil
}

func filterInboxItems(items []content.FeedItem, allowedAuthors map[string]struct{}, policy resolvedBlockPolicy) ([]content.FeedItem, bool) {
	if len(items) == 0 {
		return nil, false
	}
	kept := make([]content.FeedItem, 0, len(items))
	dropped := false
	for _, it := range items {
		if len(allowedAuthors) > 0 {
			if _, ok := allowedAuthors[it.AuthorAccountID]; !ok {
				dropped = true
				continue
			}
		}
		if feedItemBlocked(it, policy) {
			dropped = true
			continue
		}
		kept = append(kept, it)
	}
	return kept, dropped
}

func (h Handlers) collectMergedStreams(
	ctx context.Context,
	viewerAccountID string,
	authors []string,
	isGroupSubset bool,
	policy resolvedBlockPolicy,
	filterKind string,
	cur parsedUnifiedCursor,
	hasCursor bool,
	fetchLimit int,
) ([]mergedEntry, bool, error) {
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

	type streamBatch struct {
		entries []mergedEntry
		more    bool
	}
	var tasks []func(context.Context) (streamBatch, error)

	// 1. Write-fanout feed-inbox pointers: query by recipientAccountId alone unless filtering a follow-group subset!
	if h.Store != nil {
		tasks = append(tasks, func(gCtx context.Context) (streamBatch, error) {
			var batch streamBatch
			nowMs := clock.Now(h.Clock).UnixMilli()
			inboxKind := filterKind
			if inboxKind == api.KindAll {
				inboxKind = ""
			}
			inboxRaw, more, err := h.Store.ListInbox(gCtx, api.InboxQuery{
				RecipientAccountID: viewerAccountID,
				AuthorAccountIDs:   inboxAuthors,
				Kind:               inboxKind,
				BeforeCreatedAt:    cur.T,
				BeforeMergeID:      cur.ID,
				HasCursor:          hasCursor,
				Limit:              fetchLimit,
				Now:                nowMs,
			})
			if err != nil {
				return batch, err
			}
			if more {
				batch.more = true
			}
			var inboxLast content.FeedItem
			hasLast := len(inboxRaw) > 0
			if hasLast {
				inboxLast = inboxRaw[len(inboxRaw)-1]
			}
			kept, dropped := filterInboxItems(inboxRaw, allowedAuthors, policy)
			if (dropped || policy.hasFeedItemFilter()) && len(kept) < fetchLimit && more && hasLast {
				extra, extraMore, extraErr := h.Store.ListInbox(gCtx, api.InboxQuery{
					RecipientAccountID: viewerAccountID,
					AuthorAccountIDs:   inboxAuthors,
					Kind:               inboxKind,
					BeforeCreatedAt:    inboxLast.CreatedAt,
					BeforeMergeID:      api.MergeID(inboxLast),
					HasCursor:          true,
					Limit:              fetchLimit,
					Now:                nowMs,
				})
				if extraErr == nil {
					if extraMore {
						batch.more = true
					}
					for _, it := range extra {
						if _, ok := allowedAuthors[it.AuthorAccountID]; !ok || feedItemBlocked(it, policy) {
							continue
						}
						kept = append(kept, it)
						if len(kept) >= fetchLimit {
							batch.more = true
							break
						}
					}
				}
			}
			for _, it := range kept {
				entry := entryFromFeedItem(it)
				if hasCursor && !afterParsedCursor(entry.t, entry.id, cur) {
					continue
				}
				batch.entries = append(batch.entries, entry)
			}
			return batch, nil
		})
	}

	// 2. Live read-fanout from passive feed.sources@1 contributors ONLY for celebrity or unpushed legacy authors.
	if h.Sources != nil && len(pullAuthors) > 0 {
		var sources []content.FeedSource
		if filterKind == api.KindAll {
			sources = h.Sources.All()
		} else if src, ok := h.Sources.Get(filterKind); ok {
			sources = []content.FeedSource{src}
		}
		for _, sourceSpec := range sources {
			src := sourceSpec
			if src.ListFeed == nil {
				continue
			}
			tasks = append(tasks, func(gCtx context.Context) (streamBatch, error) {
				var batch streamBatch
				beforeT, beforeID, activeCursor := sourceCursorForKind(src.Kind, cur, hasCursor)
				raw, more, err := src.ListFeed(gCtx, content.FeedQuery{
					AuthorAccountIDs: pullAuthors,
					ViewerAccountID:  viewerAccountID,
					BeforeCreatedAt:  beforeT,
					BeforeID:         beforeID,
					HasCursor:        activeCursor,
					Limit:            fetchLimit,
				})
				if err != nil {
					return batch, err
				}
				if more {
					batch.more = true
				}
				var lastItem content.FeedItem
				hasLast := len(raw) > 0
				if hasLast {
					lastItem = raw[len(raw)-1]
				}
				kept := filterFeedItemsBlocked(raw, policy)
				if policy.hasFeedItemFilter() && len(kept) < fetchLimit && more && hasLast {
					nextBeforeID := lastItem.ID
					if src.Kind == api.KindVideo {
						if vid := api.ExtractInt64(lastItem.Extra, "videoId"); vid > 0 {
							nextBeforeID = strconv.FormatInt(vid, 10)
						}
					}
					extra, extraMore, extraErr := src.ListFeed(gCtx, content.FeedQuery{
						AuthorAccountIDs: pullAuthors,
						ViewerAccountID:  viewerAccountID,
						BeforeCreatedAt:  lastItem.CreatedAt,
						BeforeID:         nextBeforeID,
						HasCursor:        true,
						Limit:            fetchLimit,
					})
					if extraErr == nil {
						if extraMore {
							batch.more = true
						}
						for _, it := range extra {
							if feedItemBlocked(it, policy) {
								continue
							}
							kept = append(kept, it)
							if len(kept) >= fetchLimit {
								batch.more = true
								break
							}
						}
					}
				}
				for _, it := range kept {
					if it.Kind == "" {
						it.Kind = src.Kind
					}
					entry := entryFromFeedItem(it)
					if hasCursor && !afterParsedCursor(entry.t, entry.id, cur) {
						continue
					}
					batch.entries = append(batch.entries, entry)
				}
				return batch, nil
			})
		}
	}

	// 3. Legacy videos.author-feed@1 fallback ONLY when feed.sources@1 does not already cover "video".
	if h.Videos != nil && !hasVideoSource && len(pullAuthors) > 0 && (filterKind == api.KindAll || filterKind == api.KindVideo) {
		tasks = append(tasks, func(gCtx context.Context) (streamBatch, error) {
			var batch streamBatch
			var beforeU, beforeV int64
			if hasCursor {
				if cur.Prefix == "v:" && cur.HasNumericVideoID {
					beforeU = cur.T
					beforeV = cur.VideoID
				} else if cur.Prefix == "v:" {
					beforeU = cur.T
					if beforeU < math.MaxInt64 {
						beforeU++
					}
					beforeV = 0
				} else {
					beforeU = cur.T
					beforeV = 0
				}
			}
			vRaw, vMore, err := h.Videos.CursorByAuthors(gCtx, pullAuthors, excludedTags, beforeU, beforeV, hasCursor, fetchLimit)
			if err != nil {
				return batch, err
			}
			if vMore {
				batch.more = true
			}
			var vLast AuthorFeedItem
			vHasLast := len(vRaw) > 0
			if vHasLast {
				vLast = vRaw[len(vRaw)-1]
			}
			vKept := filterFeedText(vRaw, textMatch)
			if textMatch != nil && len(vKept) < fetchLimit && vMore && vHasLast {
				extra, extraMore, extraErr := h.Videos.CursorByAuthors(gCtx, pullAuthors, excludedTags, vLast.UploadedAt, vLast.VideoID, true, fetchLimit)
				if extraErr == nil {
					if extraMore {
						batch.more = true
					}
					for _, it := range extra {
						if textMatch(it.Title) || textMatch(it.Description) {
							continue
						}
						vKept = append(vKept, it)
						if len(vKept) >= fetchLimit {
							batch.more = true
							break
						}
					}
				}
			}
			for _, it := range vKept {
				entry := entryFromVideo(it)
				if hasCursor && !afterParsedCursor(entry.t, entry.id, cur) {
					continue
				}
				batch.entries = append(batch.entries, entry)
			}
			return batch, nil
		})
	}

	// 4. Legacy moments.author-feed@1 fallback ONLY when feed.sources@1 does not already cover "moment".
	if h.Moments != nil && !hasMomentSource && len(pullAuthors) > 0 && (filterKind == api.KindAll || filterKind == api.KindMoment) {
		tasks = append(tasks, func(gCtx context.Context) (streamBatch, error) {
			var batch streamBatch
			beforeT, beforeID, _ := sourceCursorForKind(api.KindMoment, cur, hasCursor)
			mRaw, mMore, err := h.Moments.CursorByAuthors(gCtx, viewerAccountID, pullAuthors, beforeT, beforeID, fetchLimit)
			if err != nil {
				return batch, err
			}
			if mMore {
				batch.more = true
			}
			var mLast MomentFeedItem
			mHasLast := len(mRaw) > 0
			if mHasLast {
				mLast = mRaw[len(mRaw)-1]
			}
			mKept := filterMomentText(mRaw, textMatch)
			if textMatch != nil && len(mKept) < fetchLimit && mMore && mHasLast {
				extra, extraMore, extraErr := h.Moments.CursorByAuthors(gCtx, viewerAccountID, pullAuthors, mLast.CreatedAt, mLast.MomentID, fetchLimit)
				if extraErr == nil {
					if extraMore {
						batch.more = true
					}
					for _, it := range extra {
						if textMatch(it.Title) || textMatch(it.Body) {
							continue
						}
						mKept = append(mKept, it)
						if len(mKept) >= fetchLimit {
							batch.more = true
							break
						}
					}
				}
			}
			for _, it := range mKept {
				entry := entryFromMoment(it)
				if hasCursor && !afterParsedCursor(entry.t, entry.id, cur) {
					continue
				}
				batch.entries = append(batch.entries, entry)
			}
			return batch, nil
		})
	}

	batches := make([]streamBatch, len(tasks))
	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(8)
	for idx, fn := range tasks {
		i, task := idx, fn
		g.Go(func() error {
			res, err := task(gCtx)
			if err != nil {
				return err
			}
			batches[i] = res
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return nil, false, err
	}

	candidates := make([]mergedEntry, 0, fetchLimit*2)
	anyMore := false
	for _, b := range batches {
		if b.more {
			anyMore = true
		}
		candidates = append(candidates, b.entries...)
	}

	merged := mergeAndDeduplicate(candidates)
	// Preserve deterministic ordering across identical stream snapshots.
	slices.SortStableFunc(merged, compareMerged)
	return merged, anyMore, nil
}
