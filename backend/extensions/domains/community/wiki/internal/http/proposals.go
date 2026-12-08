package httpapi

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/diff"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/internal/richtext"
)

func (h Handlers) createProposal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.requireEnabled(w, r)
	if !ok {
		return
	}
	release, allowed, retryAfter := admission.BeginWithRetry(r.Context(), h.Admission, admission.Interaction, admission.VerifiedUUID(p.AccountID))
	if !allowed {
		h.writeRateLimited(w, r, retryAfter)
		return
	}
	defer release()

	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	if entry.Locked {
		isMod := false
		if h.Permissions != nil {
			if permOK, permErr := h.Permissions.AllowedPermission(r.Context(), p, AdminModeratePermission); permErr == nil && permOK {
				isMod = true
			}
		}
		if !isMod {
			h.writeErr(w, r, http.StatusForbidden, "wiki.entry_locked")
			return
		}
	}

	var in CreateProposalRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}

	baseRevNum := in.BaseRevision
	if baseRevNum == 0 {
		baseRevNum = entry.CurrentRevision
	}
	if baseRevNum < 0 || baseRevNum > entry.CurrentRevision {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_revision")
		return
	}

	baseRev, err := h.Store.GetRevision(r.Context(), entry.EntryID, baseRevNum)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	proposedTitle := baseRev.Title
	if in.ProposedTitle != nil {
		proposedTitle = strings.TrimSpace(*in.ProposedTitle)
	}
	proposedSummary := baseRev.Summary
	if in.ProposedSummary != nil {
		proposedSummary = strings.TrimSpace(*in.ProposedSummary)
	}
	changeSummary := strings.TrimSpace(in.ChangeSummary)
	if proposedTitle == "" || utf8.RuneCountInString(proposedTitle) > maxTitleRunes ||
		utf8.RuneCountInString(proposedSummary) > maxSummaryRunes ||
		utf8.RuneCountInString(changeSummary) > maxChangeSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	proposedAliases := slices.Clone(baseRev.Aliases)
	if in.ProposedAliases != nil {
		normAliases, aliasErr := richtext.NormalizeAliases(*in.ProposedAliases, cfg.MaxAliasesPerEntry)
		if aliasErr != nil {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_aliases")
			return
		}
		proposedAliases = normAliases
	}

	proposedBody := baseRev.BodyMarkdown
	if in.ProposedBodyMarkdown != nil {
		proposedBody = *in.ProposedBodyMarkdown
	}
	if _, procErr := h.processor().Process(proposedBody, cfg.MaxBodyRunes); procErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_body")
		return
	}

	proposedTagIDs := slices.Clone(baseRev.TagIDs)
	if in.ProposedTagIDs != nil {
		canonicalTags, tagsValid, tagErr := h.normalizeAndCanonicalizeTags(r.Context(), *in.ProposedTagIDs, cfg.MaxTagsPerEntry)
		if tagErr != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
			return
		}
		if !tagsValid {
			h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
			return
		}
		proposedTagIDs = canonicalTags
	}

	if proposedTitle == baseRev.Title &&
		proposedSummary == baseRev.Summary &&
		proposedBody == baseRev.BodyMarkdown &&
		slices.Equal(proposedAliases, baseRev.Aliases) &&
		slices.Equal(proposedTagIDs, baseRev.TagIDs) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.no_changes")
		return
	}

	if !h.checkContentFilter(r.Context(), proposedTitle, proposedSummary, proposedBody, strings.Join(proposedAliases, " "), changeSummary) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.content_blocked")
		return
	}

	saved, err := h.Store.CreateProposal(r.Context(), api.CreateProposalInput{
		EntryID:              entry.EntryID,
		BaseRevision:         baseRevNum,
		ProposerAccountID:    p.AccountID,
		ProposerUID:          p.UID,
		ProposedTitle:        proposedTitle,
		ProposedSummary:      proposedSummary,
		ProposedAliases:      proposedAliases,
		ProposedBodyMarkdown: proposedBody,
		ProposedTagIDs:       proposedTagIDs,
		ChangeSummary:        changeSummary,
		MaxPendingPerUser:    cfg.MaxPendingProposalsPerUser,
		Now:                  clock.Now(h.Clock).UnixMilli(),
	})
	switch {
	case errors.Is(err, api.ErrTooManyPendingProposals):
		h.writeErr(w, r, http.StatusConflict, "wiki.too_many_pending_proposals")
		return
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	profiles := h.fetchProfileMap(r.Context(), []string{saved.ProposerAccountID})
	tagCards := h.fetchTagCards(r.Context(), saved.ProposedTagIDs, transport.AcceptedLocales(r.Context()))
	propSnap := proposalSnapshot(saved)
	baseDiff := diff.Compare(revisionSnapshot(baseRev), propSnap)
	curDiff := diff.Compare(entrySnapshot(entry), propSnap)

	h.Responder.Created(w, r, ProposalDetailDTO{
		ProposalSummaryDTO:   toProposalSummary(saved, profiles, tagCards),
		ProposedBodyMarkdown: saved.ProposedBodyMarkdown,
		CurrentRevision:      entry.CurrentRevision,
		IsStale:              entry.CurrentRevision != saved.BaseRevision,
		DiffFromBase:         toDiffResultDTO(baseDiff),
		DiffFromCurrent:      toDiffResultDTO(curDiff),
	})
}

func (h Handlers) listProposals(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status != "" && status != "all" &&
		status != api.ProposalStatusPending &&
		status != api.ProposalStatusApproved &&
		status != api.ProposalStatusRejected &&
		status != api.ProposalStatusWithdrawn {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_status")
		return
	}

	rows, total, err := h.Store.ListProposals(r.Context(), entry.EntryID, status, pg.Page, pg.PageSize)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	accountIDs := make([]string, 0, len(rows))
	allTagIDs := make([]int64, 0, len(rows)*2)
	for _, row := range rows {
		accountIDs = append(accountIDs, row.ProposerAccountID)
		allTagIDs = append(allTagIDs, row.ProposedTagIDs...)
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	tagCards := h.fetchTagCards(r.Context(), allTagIDs, transport.AcceptedLocales(r.Context()))

	items := make([]ProposalSummaryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toProposalSummary(row, profiles, tagCards))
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

func (h Handlers) getProposal(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	proposalID := strings.TrimSpace(r.PathValue("proposalId"))
	if proposalID == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
		return
	}
	prop, err := h.Store.GetProposal(r.Context(), proposalID)
	if errors.Is(err, api.ErrProposalNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	entry, err := h.Store.GetEntryByID(r.Context(), prop.EntryID)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	baseRev, err := h.Store.GetRevision(r.Context(), prop.EntryID, prop.BaseRevision)
	if err != nil && !errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	propSnap := proposalSnapshot(prop)
	curSnap := entrySnapshot(entry)
	baseSnap := curSnap
	if err == nil {
		baseSnap = revisionSnapshot(baseRev)
	}

	profiles := h.fetchProfileMap(r.Context(), []string{prop.ProposerAccountID})
	tagCards := h.fetchTagCards(r.Context(), prop.ProposedTagIDs, transport.AcceptedLocales(r.Context()))
	h.Responder.OK(w, r, ProposalDetailDTO{
		ProposalSummaryDTO:   toProposalSummary(prop, profiles, tagCards),
		ProposedBodyMarkdown: prop.ProposedBodyMarkdown,
		CurrentRevision:      entry.CurrentRevision,
		IsStale:              entry.CurrentRevision != prop.BaseRevision,
		DiffFromBase:         toDiffResultDTO(diff.Compare(baseSnap, propSnap)),
		DiffFromCurrent:      toDiffResultDTO(diff.Compare(curSnap, propSnap)),
	})
}

func (h Handlers) withdrawProposal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	proposalID := strings.TrimSpace(r.PathValue("proposalId"))
	if proposalID == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
		return
	}
	err := h.Store.WithdrawProposal(r.Context(), proposalID, p.AccountID, clock.Now(h.Clock).UnixMilli())
	switch {
	case errors.Is(err, api.ErrProposalNotFound):
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
	case errors.Is(err, api.ErrForbidden):
		h.writeErr(w, r, http.StatusForbidden, "wiki.forbidden")
	case errors.Is(err, api.ErrProposalNotPending):
		h.writeErr(w, r, http.StatusConflict, "wiki.proposal_not_pending")
	case err != nil:
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	default:
		h.Responder.NoContent(w, r)
	}
}

func entrySnapshot(e api.Entry) diff.Snapshot {
	return diff.Snapshot{
		Title:        e.Title,
		Summary:      e.Summary,
		Aliases:      e.Aliases,
		TagIDs:       e.TagIDs,
		BodyMarkdown: e.BodyMarkdown,
	}
}

func revisionSnapshot(r api.Revision) diff.Snapshot {
	return diff.Snapshot{
		Title:        r.Title,
		Summary:      r.Summary,
		Aliases:      r.Aliases,
		TagIDs:       r.TagIDs,
		BodyMarkdown: r.BodyMarkdown,
	}
}

func proposalSnapshot(p api.Proposal) diff.Snapshot {
	return diff.Snapshot{
		Title:        p.ProposedTitle,
		Summary:      p.ProposedSummary,
		Aliases:      p.ProposedAliases,
		TagIDs:       p.ProposedTagIDs,
		BodyMarkdown: p.ProposedBodyMarkdown,
	}
}
