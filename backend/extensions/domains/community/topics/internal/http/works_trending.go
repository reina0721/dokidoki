package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/api"
)

func (h Handlers) checkListCompliance(w http.ResponseWriter, r *http.Request, viewer *access.Principal) (bool, bool) {
	if h.Guard == nil {
		return viewer != nil && viewer.YouthMode, true
	}
	decision, ok := h.Guard.CheckCompliance(w, r, viewer, access.RatingAll, true)
	if !ok {
		return false, false
	}
	return decision.YouthOnly, true
}

func (h Handlers) attachWork(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	if topic.Status != api.TopicStatusActive {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return
	}

	var in AttachWorkRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	kind := strings.ToLower(strings.TrimSpace(in.WorkKind))
	if !isValidWorkKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_work_kind")
		return
	}
	workID := strings.TrimSpace(in.WorkID)
	if workID == "" || len(workID) > maxWorkIDLen {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	if in.Engagement < 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	publishedAt, tsOK := parseOptionalRFC3339(in.PublishedAt)
	if !tsOK {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}

	isHost, isAdmin, canCurate := h.authorizeHostOrAdmin(r.Context(), topic, p)
	if topic.Locked && !canCurate {
		h.writeErr(w, r, http.StatusConflict, "topics.locked")
		return
	}

	authorAccountID := p.AccountID
	authorUID := p.UID
	engagement := in.Engagement
	if h.Works != nil {
		ws, found, err := h.Works.ResolveWork(r.Context(), p.AccountID, kind, workID)
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
			return
		}
		if !found {
			h.writeErr(w, r, http.StatusNotFound, "topics.work_not_found")
			return
		}
		vis := strings.ToLower(strings.TrimSpace(ws.Visibility))
		if vis != "" && vis != "public" {
			h.writeErr(w, r, http.StatusForbidden, "topics.work_not_public")
			return
		}
		if ws.AuthorAccountID != "" && ws.AuthorAccountID != p.AccountID && !isHost && !isAdmin {
			h.writeErr(w, r, http.StatusForbidden, "topics.forbidden")
			return
		}
		if ws.AuthorAccountID != "" {
			authorAccountID = ws.AuthorAccountID
		}
		if ws.AuthorUID > 0 {
			authorUID = ws.AuthorUID
		}
		if engagement == 0 && ws.Popularity > 0 {
			engagement = ws.Popularity
		}
		if publishedAt == 0 && ws.CreatedAt > 0 {
			publishedAt = ws.CreatedAt
		}
	}

	now := h.nowMillis()
	if publishedAt == 0 {
		publishedAt = now
	}
	cfg := h.settings(r.Context())

	res, err := h.Store.AttachWork(r.Context(), api.AttachWorkInput{
		TopicID:         topic.TopicID,
		WorkKind:        kind,
		WorkID:          workID,
		AuthorAccountID: authorAccountID,
		AuthorUID:       authorUID,
		Engagement:      engagement,
		PublishedAt:     publishedAt,
		HotGravity:      cfg.HotGravity,
		AllowLocked:     canCurate,
		Now:             now,
	})
	switch {
	case errors.Is(err, api.ErrTopicNotFound), errors.Is(err, api.ErrTopicArchived):
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
	case errors.Is(err, api.ErrTopicLocked):
		h.writeErr(w, r, http.StatusConflict, "topics.locked")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
	default:
		h.purgeTrendingCache()
		dto := AttachWorkResultDTO{
			TopicID:       res.Link.TopicID,
			WorkKind:      res.Link.WorkKind,
			WorkID:        res.Link.WorkID,
			Engagement:    res.Link.Engagement,
			HotScore:      res.Link.HotScore,
			TopicHotScore: res.TopicHotScore,
			TopicWorks:    res.TopicWorks,
			Created:       res.Created,
			PublishedAt:   formatMillis(res.Link.PublishedAt),
			AttachedAt:    formatMillis(res.Link.CreatedAt),
		}
		if res.Created {
			h.Responder.Created(w, r, dto)
			return
		}
		h.Responder.OK(w, r, dto)
	}
}

type viewerBlockFilter struct {
	authors    map[string]struct{}
	keywords   []string
	textFilter func(string) bool
}

func (h Handlers) loadViewerBlockFilter(ctx context.Context, viewer *access.Principal) viewerBlockFilter {
	var f viewerBlockFilter
	if viewer == nil || viewer.AccountID == "" || h.ContentPolicy == nil {
		return f
	}
	if rules, err := h.ContentPolicy.ForAccount(ctx, viewer.AccountID); err == nil {
		if len(rules.Authors) > 0 {
			f.authors = make(map[string]struct{}, len(rules.Authors))
			for _, a := range rules.Authors {
				if a != nil && *a != "" {
					f.authors[*a] = struct{}{}
				}
			}
		}
		for _, kw := range rules.Keywords {
			if clean := strings.ToLower(strings.TrimSpace(kw)); clean != "" {
				f.keywords = append(f.keywords, clean)
			}
		}
	}
	if tf, err := h.ContentPolicy.TextFilter(ctx, viewer.AccountID); err == nil {
		f.textFilter = tf
	}
	return f
}

func (f viewerBlockFilter) blocksAuthor(accountID string) bool {
	if accountID == "" || len(f.authors) == 0 {
		return false
	}
	_, blocked := f.authors[accountID]
	return blocked
}

func (f viewerBlockFilter) blocksText(text string) bool {
	if text == "" {
		return false
	}
	if f.textFilter != nil && f.textFilter(text) {
		return true
	}
	if len(f.keywords) > 0 {
		lower := strings.ToLower(text)
		for _, kw := range f.keywords {
			if strings.Contains(lower, kw) {
				return true
			}
		}
	}
	return false
}

func (h Handlers) listTopicWorks(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	youthOnly, complianceOK := h.checkListCompliance(w, r, viewer)
	if !complianceOK {
		return
	}

	topic, ok := h.requireTopic(w, r)
	if !ok {
		return
	}
	if topic.Status != api.TopicStatusActive && !h.isAdminPrincipal(r.Context(), viewer) {
		h.writeErr(w, r, http.StatusNotFound, "topics.not_found")
		return
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination", errs...)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != "" && !isValidWorkKind(kind) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_work_kind")
		return
	}
	sortMode := strings.ToLower(strings.TrimSpace(q.Get("sort")))
	if sortMode == "" {
		sortMode = api.WorkSortHot
	}
	if sortMode != api.WorkSortHot && sortMode != api.WorkSortLatest {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination")
		return
	}

	links, total, err := h.Store.ListTopicWorks(r.Context(), api.ListTopicWorksQuery{
		TopicID:  topic.TopicID,
		WorkKind: kind,
		Sort:     sortMode,
		Page:     pg.Page,
		PageSize: pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}

	var viewerID string
	if viewer != nil {
		viewerID = viewer.AccountID
	}
	blockFilter := h.loadViewerBlockFilter(r.Context(), viewer)

	pinnedSet := make(map[string]struct{}, len(topic.PinnedWorks))
	for _, pw := range topic.PinnedWorks {
		pinnedSet[pw.WorkKind+":"+pw.WorkID] = struct{}{}
	}

	type hydratedEntry struct {
		link api.TopicWorkLink
		work *content.WorkSummary
	}
	kept := make([]hydratedEntry, 0, len(links))
	accountIDs := make([]string, 0, len(links))

	for _, link := range links {
		if blockFilter.blocksAuthor(link.AuthorAccountID) {
			continue
		}
		var wsPtr *content.WorkSummary
		if h.Works != nil {
			ws, found, wErr := h.Works.ResolveWork(r.Context(), viewerID, link.WorkKind, link.WorkID)
			if wErr != nil || !found {
				continue
			}
			if youthOnly && !ws.YouthApproved {
				continue
			}
			if blockFilter.blocksAuthor(ws.AuthorAccountID) {
				continue
			}
			if blockFilter.blocksText(ws.Title) || blockFilter.blocksText(ws.Summary) {
				continue
			}
			copyWS := ws
			wsPtr = &copyWS
			if ws.AuthorAccountID != "" {
				accountIDs = append(accountIDs, ws.AuthorAccountID)
			}
		}
		if link.AuthorAccountID != "" {
			accountIDs = append(accountIDs, link.AuthorAccountID)
		}
		kept = append(kept, hydratedEntry{link: link, work: wsPtr})
	}

	cards := h.fetchProfileMap(r.Context(), accountIDs)
	items := make([]TopicWorkItemDTO, 0, len(kept))
	for _, entry := range kept {
		authorAccountID := entry.link.AuthorAccountID
		authorUID := entry.link.AuthorUID
		if entry.work != nil {
			if entry.work.AuthorAccountID != "" {
				authorAccountID = entry.work.AuthorAccountID
			}
			if entry.work.AuthorUID > 0 {
				authorUID = entry.work.AuthorUID
			}
		}
		card, hasCard := cards[authorAccountID]
		authorDTO := toUserCard(card, hasCard)
		var workDTO *WorkSummaryDTO
		if entry.work != nil {
			workDTO = toWorkSummaryDTO(*entry.work, authorDTO)
		}
		_, isPinned := pinnedSet[entry.link.WorkKind+":"+entry.link.WorkID]
		items = append(items, TopicWorkItemDTO{
			TopicID:     entry.link.TopicID,
			WorkKind:    entry.link.WorkKind,
			WorkID:      entry.link.WorkID,
			AuthorUID:   authorUID,
			Author:      authorDTO,
			Engagement:  entry.link.Engagement,
			HotScore:    entry.link.HotScore,
			Pinned:      isPinned,
			Work:        workDTO,
			PublishedAt: formatMillis(entry.link.PublishedAt),
			AttachedAt:  formatMillis(entry.link.CreatedAt),
		})
	}

	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) listTrendingTopics(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	var sub admission.Subject
	if viewer != nil {
		sub = admission.VerifiedUUID(viewer.AccountID)
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Lookup, sub)
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	q := r.URL.Query()
	category := strings.ToLower(strings.TrimSpace(q.Get("category")))
	if utf8.RuneCountInString(category) > maxCategoryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_input")
		return
	}
	limit := 20
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 100 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "topics.invalid_pagination")
			return
		}
		limit = parsed
	}

	cfg := h.settings(r.Context())
	ttl := time.Duration(cfg.TrendingCacheTTLSeconds) * time.Second
	cacheKey := category + "|" + strconv.Itoa(limit)

	rows, err := hotcache.GetOrLoadWithTTL(r.Context(), h.trendingCache, cacheKey, func(loadCtx context.Context) ([]api.Topic, time.Duration, error) {
		loaded, lErr := h.Store.ListTrendingTopics(loadCtx, category, limit)
		if lErr != nil {
			return nil, 0, lErr
		}
		return loaded, ttl, nil
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "topics.service_unavailable")
		return
	}

	items := make([]TopicSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toTopicSummary(row))
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	h.Responder.OK(w, r, items)
}
