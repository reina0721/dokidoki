package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

func (h Handlers) adminListArticles(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" && !validStatus(status) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_status")
		return
	}
	var authorUID int64
	if rawUID := strings.TrimSpace(q.Get("authorUid")); rawUID != "" {
		uid, err := strconv.ParseInt(rawUID, 10, 64)
		if err != nil || uid <= 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_uid")
			return
		}
		authorUID = uid
	}
	venueFilter := strings.ToLower(strings.TrimSpace(q.Get("venue")))
	if venueFilter != "" && venueFilter != "all" && venueFilter != "circle" && venueFilter != "standalone" {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	flaggedOnly := false
	if raw := strings.TrimSpace(q.Get("flagged")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		flaggedOnly = parsed
	}
	hasAttachments := false
	if raw := strings.TrimSpace(q.Get("hasAttachments")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		hasAttachments = parsed
	}
	circleID := strings.TrimSpace(q.Get("circleId"))
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	tag := strings.TrimSpace(q.Get("tag"))
	if utf8.RuneCountInString(tag) > maxTagRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	rows, total, err := h.Store.ListAdminArticles(r.Context(), api.ListArticlesQuery{
		Status:         status,
		AuthorUID:      authorUID,
		CircleID:       circleID,
		VenueFilter:    venueFilter,
		FlaggedOnly:    flaggedOnly,
		HasAttachments: hasAttachments,
		Tag:            tag,
		Query:          search,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	authorIDs := make([]string, 0, len(rows))
	articleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		articleIDs = append(articleIDs, row.ArticleID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	disclosures := h.fetchDisclosures(r.Context(), articleIDs)
	circleBadges := h.fetchCircleBadgeMap(r.Context(), rows)
	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.AuthorAccountID]
		sum := toArticleSummary(row, toAuthorCard(card, ok), disclosures["article:"+row.ArticleID])
		if circleBadges != nil && row.CircleID != "" {
			if cb := circleBadges[row.CircleID]; cb != nil {
				copied := *cb
				copied.FlairID = row.FlairID
				sum.Circle = &copied
			}
		}
		items = append(items, sum)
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

func (h Handlers) adminGetArticle(w http.ResponseWriter, r *http.Request, reviewer access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetAdminArticle(r.Context(), id)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.writeArticleDetail(w, r, art, reviewer.AccountID)
	}
}

func (h Handlers) adminListPending(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListPendingArticles(r.Context(), pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	authorIDs := make([]string, 0, len(rows))
	articleIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		authorIDs = append(authorIDs, row.AuthorAccountID)
		articleIDs = append(articleIDs, row.ArticleID)
	}
	cards := h.fetchProfileMap(r.Context(), authorIDs)
	disclosures := h.fetchDisclosures(r.Context(), articleIDs)
	circleBadges := h.fetchCircleBadgeMap(r.Context(), rows)
	items := make([]ArticleSummaryDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.AuthorAccountID]
		sum := toArticleSummary(row, toAuthorCard(card, ok), disclosures["article:"+row.ArticleID])
		if circleBadges != nil && row.CircleID != "" {
			if cb := circleBadges[row.CircleID]; cb != nil {
				copied := *cb
				copied.FlairID = row.FlairID
				sum.Circle = &copied
			}
		}
		items = append(items, sum)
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

func (h Handlers) adminGetPending(w http.ResponseWriter, r *http.Request, reviewer access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("articleId"))
	art, err := h.Store.GetArticle(r.Context(), id)
	switch {
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	case art.Status != api.StatusPending:
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	default:
		h.writeArticleDetail(w, r, art, reviewer.AccountID)
	}
}

func (h Handlers) adminApprove(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	var in AdminApproveRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	saved, err := h.Store.ApproveArticle(r.Context(), articleRef, in.YouthPoolApproved, p.AccountID, h.nowMillis())
	objID := articleRef
	if err == nil && saved.ArticleID != "" {
		objID = saved.ArticleID
	}
	event := audit.Event{
		Action:  audit.Define("articles.admin.approve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("article", objID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event)
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		disclosures := h.fetchDisclosures(r.Context(), []string{saved.ArticleID})
		card, ok := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toArticleSummary(saved, toAuthorCard(card, ok), disclosures["article:"+saved.ArticleID]))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "articles.already_published")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	}
}

func (h Handlers) adminReject(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	var in AdminRejectRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	saved, err := h.Store.RejectArticle(r.Context(), articleRef, reason, p.AccountID, h.nowMillis())
	objID := articleRef
	if err == nil && saved.ArticleID != "" {
		objID = saved.ArticleID
	}
	event := audit.Event{
		Action:  audit.Define("articles.admin.reject"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("article", objID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event)
		cards := h.fetchProfileMap(r.Context(), []string{saved.AuthorAccountID})
		disclosures := h.fetchDisclosures(r.Context(), []string{saved.ArticleID})
		card, ok := cards[saved.AuthorAccountID]
		h.Responder.OK(w, r, toArticleSummary(saved, toAuthorCard(card, ok), disclosures["article:"+saved.ArticleID]))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	case errors.Is(err, api.ErrAlreadyPublished):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "articles.already_published")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	}
}

func (h Handlers) adminDelete(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	articleRef := strings.TrimSpace(r.PathValue("articleId"))
	if articleRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
		return
	}
	err := h.Store.DeleteArticle(r.Context(), articleRef, p.AccountID, true, h.nowMillis())
	event := audit.Event{
		Action:  audit.Define("articles.admin.delete"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("article", articleRef),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.Responder.NoContent(w, r)
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "articles.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	}
}
