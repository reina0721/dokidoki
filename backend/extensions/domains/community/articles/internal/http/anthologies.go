package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

const (
	maxAnthologyTitleRunes = 120
	maxAnthologyDescRunes  = 1000
	maxAnthologyItems      = 500
	maxChapterTitleRunes   = 120
)

func (h Handlers) createAnthology(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	var in CreateAnthologyRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	title := strings.TrimSpace(in.Title)
	desc := strings.TrimSpace(in.Description)
	cover := strings.TrimSpace(in.Cover)
	if title == "" || utf8.RuneCountInString(title) > maxAnthologyTitleRunes || utf8.RuneCountInString(desc) > maxAnthologyDescRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	saved, err := h.Store.CreateAnthology(r.Context(), api.CreateAnthologyInput{
		OwnerAccountID: p.AccountID,
		OwnerUID:       p.UID,
		Title:          title,
		Description:    desc,
		Cover:          cover,
		Completed:      in.Completed,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	if errors.Is(err, api.ErrAssetOwnershipMismatch) {
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
	card, hasCard := cards[p.AccountID]
	h.Responder.Created(w, r, h.toAnthologyDTO(r.Context(), saved, toAuthorCard(card, hasCard), false, p.AccountID, false))
}

func (h Handlers) listAnthologies(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > maxSearchQueryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}
	var completed *bool
	if raw := strings.TrimSpace(q.Get("completed")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		completed = &v
	}

	rows, total, err := h.Store.ListAnthologies(r.Context(), api.ListAnthologiesQuery{
		Query:     search,
		Completed: completed,
		Page:      pg.Page,
		PageSize:  pg.PageSize,
	})
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	items := h.hydrateAnthologySummaries(r.Context(), rows)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) getAnthology(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	anth, err := h.Store.GetAnthology(r.Context(), anthologyID)
	if errors.Is(err, api.ErrAnthologyNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}

	var viewerAccountID string
	if viewer != nil {
		viewerAccountID = viewer.AccountID
	}
	if h.Blocking != nil && viewerAccountID != "" && viewerAccountID != anth.OwnerAccountID {
		blocked, byOther, _, bErr := h.Blocking.BlockRelations(r.Context(), viewerAccountID, anth.OwnerAccountID, anth.OwnerUID)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "articles.user_blocked")
			return
		}
	}

	subscribed := false
	if viewerAccountID != "" {
		if sub, subErr := h.Store.IsSubscribedAnthology(r.Context(), anthologyID, viewerAccountID); subErr == nil {
			subscribed = sub
		}
	}
	cards := h.fetchProfileMap(r.Context(), []string{anth.OwnerAccountID})
	card, hasCard := cards[anth.OwnerAccountID]
	h.Responder.OK(w, r, h.toAnthologyDTO(r.Context(), anth, toAuthorCard(card, hasCard), subscribed, viewerAccountID, true))
}

func (h Handlers) updateAnthology(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	var in UpdateAnthologyRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	upd := api.UpdateAnthologyInput{
		AnthologyID:    anthologyID,
		ActorAccountID: p.AccountID,
		Completed:      in.Completed,
		Now:            clock.Now(h.Clock).UnixMilli(),
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || utf8.RuneCountInString(t) > maxAnthologyTitleRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Title = &t
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if utf8.RuneCountInString(d) > maxAnthologyDescRunes {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		upd.Description = &d
	}
	if in.Cover != nil {
		c := strings.TrimSpace(*in.Cover)
		upd.Cover = &c
	}

	saved, err := h.Store.UpdateAnthology(r.Context(), upd)
	switch {
	case errors.Is(err, api.ErrAnthologyNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		h.writeErr(w, r, http.StatusForbidden, "articles.asset_ownership_mismatch")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
		card, hasCard := cards[p.AccountID]
		h.Responder.OK(w, r, h.toAnthologyDTO(r.Context(), saved, toAuthorCard(card, hasCard), false, p.AccountID, false))
	}
}

func (h Handlers) deleteAnthology(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	err := h.Store.DeleteAnthology(r.Context(), anthologyID, p.AccountID)
	switch {
	case errors.Is(err, api.ErrAnthologyNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func (h Handlers) setAnthologyArticles(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	var in SetAnthologyArticlesRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if len(in.Items) > maxAnthologyItems {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
		return
	}

	seen := make(map[string]struct{}, len(in.Items))
	normalized := make([]api.AnthologyItem, 0, len(in.Items))
	for i, item := range in.Items {
		id := strings.TrimSpace(item.ArticleID)
		chTitle := strings.TrimSpace(item.ChapterTitle)
		if id == "" || utf8.RuneCountInString(chTitle) > maxChapterTitleRunes || item.Order < 0 {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_input")
			return
		}
		if _, dup := seen[id]; dup {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.duplicate_anthology_article")
			return
		}
		seen[id] = struct{}{}
		order := item.Order
		if order == 0 {
			order = i + 1
		}
		normalized = append(normalized, api.AnthologyItem{
			ArticleID:    id,
			Order:        order,
			ChapterTitle: chTitle,
		})
	}

	saved, err := h.Store.SetAnthologyArticles(r.Context(), anthologyID, p.AccountID, normalized, clock.Now(h.Clock).UnixMilli())
	switch {
	case errors.Is(err, api.ErrAnthologyNotFound):
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "articles.forbidden")
	case errors.Is(err, api.ErrAnthologyArticleAccess):
		h.writeErr(w, r, http.StatusForbidden, "articles.anthology_article_forbidden")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
	default:
		cards := h.fetchProfileMap(r.Context(), []string{p.AccountID})
		card, hasCard := cards[p.AccountID]
		h.Responder.OK(w, r, h.toAnthologyDTO(r.Context(), saved, toAuthorCard(card, hasCard), false, p.AccountID, true))
	}
}

func (h Handlers) subscribeAnthology(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	saved, _, err := h.Store.SubscribeAnthology(r.Context(), anthologyID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	if errors.Is(err, api.ErrAnthologyNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, SubscriptionStatusDTO{
		AnthologyID:     saved.AnthologyID,
		Subscribed:      true,
		SubscriberCount: saved.SubscriberCount,
	})
}

func (h Handlers) unsubscribeAnthology(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	anthologyID := strings.TrimSpace(r.PathValue("anthologyId"))
	saved, _, err := h.Store.UnsubscribeAnthology(r.Context(), anthologyID, p.AccountID)
	if errors.Is(err, api.ErrAnthologyNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "articles.anthology_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	h.Responder.OK(w, r, SubscriptionStatusDTO{
		AnthologyID:     saved.AnthologyID,
		Subscribed:      false,
		SubscriberCount: saved.SubscriberCount,
	})
}

func (h Handlers) listMyAnthologySubscriptions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}
	rows, total, err := h.Store.ListSubscribedAnthologies(r.Context(), p.AccountID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	ownerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		ownerIDs = append(ownerIDs, row.OwnerAccountID)
	}
	cards := h.fetchProfileMap(r.Context(), ownerIDs)
	items := make([]AnthologyDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.OwnerAccountID]
		items = append(items, h.toAnthologyDTO(r.Context(), row, toAuthorCard(card, ok), true, p.AccountID, false))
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

func (h Handlers) listUserAnthologies(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_uid")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "articles.invalid_pagination", errs...)
		return
	}

	var ownerAccountID string
	if h.Accounts != nil {
		acct, found, aErr := h.Accounts.ByUID(r.Context(), uid)
		if aErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if found {
			ownerAccountID = acct.AccountID
		}
	}
	if h.Blocking != nil && viewer != nil && ownerAccountID != "" && viewer.AccountID != ownerAccountID {
		blocked, byOther, _, bErr := h.Blocking.BlockRelations(r.Context(), viewer.AccountID, ownerAccountID, uid)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
			return
		}
		if blocked || byOther {
			h.writeErr(w, r, http.StatusForbidden, "articles.user_blocked")
			return
		}
	}

	q := api.ListAnthologiesQuery{
		OwnerAccountID: ownerAccountID,
		Page:           pg.Page,
		PageSize:       pg.PageSize,
	}
	if ownerAccountID == "" {
		q.OwnerUID = uid
	}
	rows, total, err := h.Store.ListAnthologies(r.Context(), q)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "articles.service_unavailable")
		return
	}
	items := h.hydrateAnthologySummaries(r.Context(), rows)
	h.Responder.OK(w, r, items, &transport.Meta{
		Page: &transport.PageMeta{
			Page:     pg.Page,
			PageSize: pg.PageSize,
			Total:    total,
			HasMore:  int64(pg.Page*pg.PageSize) < total,
		},
	})
}

func (h Handlers) hydrateAnthologySummaries(ctx context.Context, rows []api.Anthology) []AnthologyDTO {
	ownerIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		ownerIDs = append(ownerIDs, row.OwnerAccountID)
	}
	cards := h.fetchProfileMap(ctx, ownerIDs)
	out := make([]AnthologyDTO, 0, len(rows))
	for _, row := range rows {
		card, ok := cards[row.OwnerAccountID]
		out = append(out, h.toAnthologyDTO(ctx, row, toAuthorCard(card, ok), false, "", false))
	}
	return out
}

func (h Handlers) toAnthologyDTO(ctx context.Context, a api.Anthology, owner *AuthorCardDTO, subscribed bool, viewerAccountID string, hydrateItems bool) AnthologyDTO {
	items := make([]AnthologyItemDTO, 0, len(a.Items))
	isOwner := viewerAccountID != "" && viewerAccountID == a.OwnerAccountID
	var byID map[string]api.Article
	var disclosures map[string]WorkDisclosure
	if hydrateItems && len(a.Items) > 0 {
		ids := make([]string, 0, len(a.Items))
		for _, it := range a.Items {
			ids = append(ids, it.ArticleID)
		}
		if loaded, err := h.Store.BatchGetArticles(ctx, ids); err == nil {
			byID = loaded
		}
		disclosures = h.fetchDisclosures(ctx, ids)
	}
	isFollower := false
	if hydrateItems && !isOwner && viewerAccountID != "" && h.Following != nil {
		if ok, err := h.Following.IsFollowing(ctx, viewerAccountID, a.OwnerAccountID); err == nil {
			isFollower = ok
		}
	}

	for _, it := range a.Items {
		row := AnthologyItemDTO{
			ArticleID:    it.ArticleID,
			Order:        it.Order,
			ChapterTitle: it.ChapterTitle,
		}
		if hydrateItems {
			art, ok := byID[it.ArticleID]
			if ok && h.canListAnthologyArticle(ctx, art, isOwner, isFollower, viewerAccountID) {
				summary := toArticleSummary(art, owner, disclosures["article:"+art.ArticleID])
				row.Article = &summary
				items = append(items, row)
			} else if isOwner {
				items = append(items, row)
			}
			continue
		}
		items = append(items, row)
	}

	return AnthologyDTO{
		AnthologyID:     a.AnthologyID,
		OwnerUID:        a.OwnerUID,
		Owner:           owner,
		Title:           a.Title,
		Description:     a.Description,
		Cover:           a.Cover,
		Completed:       a.Completed,
		ItemCount:       len(items),
		Items:           items,
		SubscriberCount: a.SubscriberCount,
		Subscribed:      subscribed,
		CreatedAt:       formatMillis(a.CreatedAt),
		UpdatedAt:       formatMillis(a.UpdatedAt),
	}
}

func (h Handlers) canListAnthologyArticle(ctx context.Context, a api.Article, isOwner, isFollower bool, viewerAccountID string) bool {
	if isOwner {
		return true
	}
	if a.Status != api.StatusPublished {
		return false
	}
	switch a.Visibility {
	case api.VisibilityPublic, api.VisibilityUnlisted:
		return true
	case api.VisibilityFollowersOnly:
		return isFollower
	case api.VisibilitySponsorsOnly, api.VisibilityVIPOnly, api.VisibilityPaid:
		if a.IsTrialPreview {
			return true
		}
		if viewerAccountID == "" || h.Entitlements == nil {
			return false
		}
		dec, err := h.Entitlements.CheckWorkAccess(ctx, entitlement.WorkAccessRequest{
			ViewerAccountID:  viewerAccountID,
			CreatorAccountID: a.AuthorAccountID,
			WorkKind:         "article",
			WorkID:           a.ArticleID,
			RequiredGate:     a.Visibility,
			RequiredTierID:   a.RequiredTierID,
			IsTrialPreview:   a.IsTrialPreview,
		})
		return err == nil && dec.Allowed
	default:
		return false
	}
}
