package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

func validateLocalizedTextMap(raw map[string]string, maxRunes int) (map[string]string, string) {
	if len(raw) > maxWikiLocales {
		return nil, "tags.invalid_input"
	}
	if len(raw) == 0 {
		return map[string]string{}, ""
	}
	out := make(map[string]string, len(raw))
	seen := make(map[string]bool, len(raw))
	for rawLoc, rawText := range raw {
		loc := strings.TrimSpace(rawLoc)
		if !expression.IsCanonicalBCP47(loc) {
			return nil, "tags.invalid_locale"
		}
		lower := strings.ToLower(loc)
		if seen[lower] {
			return nil, "tags.invalid_input"
		}
		seen[lower] = true
		text := strings.TrimSpace(rawText)
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > maxRunes {
			return nil, "tags.invalid_input"
		}
		out[loc] = text
	}
	return out, ""
}

func validCoverKey(key string) bool {
	if key == "" {
		return true
	}
	if utf8.RuneCountInString(key) > maxCoverKeyRunes {
		return false
	}
	for _, r := range key {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func (h Handlers) buildWikiData(ctx context.Context, requested api.Tag, canonical api.Tag, viewer *access.Principal, accepted []string, revNum int64) (TagWikiData, error) {
	parents, children, synonyms, err := h.Store.GetHierarchyAndSynonyms(ctx, canonical.TagID, accepted)
	if err != nil {
		return TagWikiData{}, err
	}
	subscribed := false
	if viewer != nil && viewer.AccountID != "" {
		if sub, err := h.Store.IsSubscribed(ctx, viewer.AccountID, canonical.TagID); err == nil {
			subscribed = sub
		}
	}
	cfg := h.settings(ctx)
	usage, effectiveLocked, manualLocked, heatLocked := h.evaluateUsageAndLock(ctx, canonical, cfg)
	summary, summaryLocale := api.ProjectLocalizedText(canonical.WikiSummary, canonical.DefaultLocale, accepted)
	desc, descLocale := api.ProjectLocalizedText(canonical.WikiDescription, canonical.DefaultLocale, accepted)

	return TagWikiData{
		TagID:                 requested.TagID,
		CanonicalTagID:        canonical.TagID,
		MergedIntoTagID:       requested.MergedIntoTagID,
		DefaultLocale:         canonical.DefaultLocale,
		DisplayName:           canonical.DisplayName,
		DisplayLocale:         canonical.DisplayLocale,
		Names:                 toLocalizedNames(canonical.Names),
		WikiSummary:           summary,
		WikiSummaryLocale:     summaryLocale,
		WikiDescription:       desc,
		WikiDescriptionLocale: descLocale,
		WikiSummaries:         canonical.WikiSummary,
		WikiDescriptions:      canonical.WikiDescription,
		CoverKey:              canonical.CoverKey,
		Locked:                effectiveLocked,
		ManualLocked:          manualLocked,
		HeatLocked:            heatLocked,
		LockReason:            canonical.LockReason,
		LockedAt:              formatMillis(canonical.LockedAt),
		UsageCount:            usage,
		SubscriberCount:       canonical.SubscriberCount,
		Subscribed:            subscribed,
		FeaturedCount:         len(canonical.FeaturedWorks),
		Parents:               toTagRelations(parents),
		Children:              toTagRelations(children),
		Synonyms:              toTagRelations(synonyms),
		RevisionNumber:        revNum,
		CreatedAt:             formatMillis(canonical.CreatedAt),
		UpdatedAt:             formatMillis(canonical.UpdatedAt),
	}, nil
}

func (h Handlers) getWiki(w http.ResponseWriter, r *http.Request, viewer *access.Principal) {
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	accepted := transport.AcceptedLocales(r.Context())
	requested, err := h.Store.GetByID(r.Context(), id, accepted)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}

	canonical := requested
	if requested.MergedIntoTagID > 0 {
		canonIDs, err := h.Store.CanonicalizeIDs(r.Context(), []int64{id})
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
			return
		}
		if len(canonIDs) > 0 && canonIDs[0] != id {
			if cTag, cErr := h.Store.GetByID(r.Context(), canonIDs[0], accepted); cErr == nil {
				canonical = cTag
			} else if !errors.Is(cErr, api.ErrNotFound) {
				h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
				return
			}
		}
	}

	data, err := h.buildWikiData(r.Context(), requested, canonical, viewer, accepted, 0)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	h.Responder.OK(w, r, data)
}

func (h Handlers) listWikiRevisions(w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_pagination", errs...)
		return
	}
	canonicalID := id
	existing, err := h.Store.GetByID(r.Context(), id, nil)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	if existing.MergedIntoTagID > 0 {
		if canonIDs, cErr := h.Store.CanonicalizeIDs(r.Context(), []int64{id}); cErr == nil && len(canonIDs) > 0 {
			canonicalID = canonIDs[0]
		}
	}
	revs, total, err := h.Store.ListWikiRevisions(r.Context(), canonicalID, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	out := make([]TagWikiRevisionDTO, 0, len(revs))
	for _, rev := range revs {
		out = append(out, toTagWikiRevisionDTO(rev))
	}
	h.Responder.OK(w, r, out, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}

func (h Handlers) updateWiki(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}

	rawBody, err := io.ReadAll(io.LimitReader(r.Body, maxWikiPatchBodySize+1))
	if err != nil || len(rawBody) == 0 || len(rawBody) > maxWikiPatchBodySize {
		h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBody, &rawMap); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
		return
	}
	var in UpdateTagWikiRequest
	dec := json.NewDecoder(strings.NewReader(string(rawBody)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
		return
	}
	if dec.More() {
		h.writeErr(w, r, http.StatusBadRequest, "tags.invalid_input")
		return
	}

	_, summarySet := rawMap["wikiSummary"]
	_, descSet := rawMap["wikiDescription"]
	_, coverSet := rawMap["coverKey"]
	if !summarySet && !descSet && !coverSet {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}

	upd := api.UpdateWikiInput{
		TagID:              id,
		WikiSummarySet:     summarySet,
		WikiDescriptionSet: descSet,
		EditorAccountID:    p.AccountID,
		EditComment:        strings.TrimSpace(in.EditComment),
		Now:                h.nowMillis(),
	}
	if utf8.RuneCountInString(upd.EditComment) > maxEditCommentRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
		return
	}
	if summarySet {
		validated, errCode := validateLocalizedTextMap(in.WikiSummary, maxWikiSummaryRunes)
		if errCode != "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
			return
		}
		upd.WikiSummary = validated
	}
	if descSet {
		validated, errCode := validateLocalizedTextMap(in.WikiDescription, maxWikiDescRunes)
		if errCode != "" {
			h.writeErr(w, r, http.StatusUnprocessableEntity, errCode)
			return
		}
		upd.WikiDescription = validated
	}
	if coverSet {
		val := ""
		if in.CoverKey != nil {
			val = strings.TrimSpace(*in.CoverKey)
		}
		if !validCoverKey(val) {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_input")
			return
		}
		upd.CoverKey = &val
	}

	existing, err := h.Store.GetByID(r.Context(), id, nil)
	if errors.Is(err, api.ErrNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	if existing.MergedIntoTagID > 0 {
		h.writeErr(w, r, http.StatusConflict, "tags.tag_merged")
		return
	}
	cfg := h.settings(r.Context())
	_, effectiveLocked, _, _ := h.evaluateUsageAndLock(r.Context(), existing, cfg)
	if effectiveLocked && !h.isTagModerator(r.Context(), p) {
		h.writeErr(w, r, http.StatusForbidden, "tags.locked")
		return
	}

	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	updated, rev, err := h.Store.UpdateWiki(r.Context(), upd)
	switch {
	case err == nil:
		accepted := transport.AcceptedLocales(r.Context())
		if localized, gErr := h.Store.GetByID(r.Context(), updated.TagID, accepted); gErr == nil {
			updated = localized
		}
		data, bErr := h.buildWikiData(r.Context(), updated, updated, &p, accepted, rev.RevisionNumber)
		if bErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
			return
		}
		h.Responder.OK(w, r, data)
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrMerged):
		h.writeErr(w, r, http.StatusConflict, "tags.tag_merged")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) subscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Guarded, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	cfg := h.settings(r.Context())
	canonID, _, subCount, err := h.Store.Subscribe(r.Context(), p.AccountID, id, cfg.MaxSubscriptionsPerUser, h.nowMillis())
	switch {
	case err == nil:
		h.Responder.OK(w, r, TagSubscriptionData{
			TagID:           canonID,
			RequestedTagID:  id,
			Subscribed:      true,
			SubscriberCount: subCount,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	case errors.Is(err, api.ErrSubscriptionLimit):
		h.writeErr(w, r, http.StatusConflict, "tags.subscription_limit_reached")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) unsubscribe(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := parsePositiveTagID(r.PathValue("tagId"))
	if !ok {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_id")
		return
	}
	canonID, _, subCount, err := h.Store.Unsubscribe(r.Context(), p.AccountID, id, h.nowMillis())
	switch {
	case err == nil:
		h.Responder.OK(w, r, TagSubscriptionData{
			TagID:           canonID,
			RequestedTagID:  id,
			Subscribed:      false,
			SubscriberCount: subCount,
		})
	case errors.Is(err, api.ErrNotFound):
		h.writeErr(w, r, http.StatusNotFound, "tags.not_found")
	default:
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
	}
}

func (h Handlers) listSubscribedTags(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	pg, errs := transport.ParseOffsetPage(r.URL.Query(), 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "tags.invalid_pagination", errs...)
		return
	}
	accepted := transport.AcceptedLocales(r.Context())
	rows, total, err := h.Store.ListSubscribedTags(r.Context(), p.AccountID, accepted, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "tags.service_unavailable")
		return
	}
	items := make([]SubscribedTagItemDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSubscribedTagItem(row, accepted))
	}
	h.Responder.OK(w, r, items, &transport.Meta{Page: &transport.PageMeta{
		Page: pg.Page, PageSize: pg.PageSize, Total: total, HasMore: int64(pg.Page*pg.PageSize) < total,
	}})
}
