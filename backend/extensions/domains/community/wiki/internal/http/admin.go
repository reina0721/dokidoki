package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
)

type adminWikiStore interface {
	ListAllProposals(ctx context.Context, entryID, status string, page, pageSize int) ([]api.Proposal, int64, error)
}

func (h Handlers) adminListProposals(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	q := r.URL.Query()
	pg, errs := transport.ParseOffsetPage(q, 20, 100, nil, "", "")
	if len(errs) > 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_pagination", errs...)
		return
	}
	status := strings.ToLower(strings.TrimSpace(q.Get("status")))
	if status == "" {
		status = api.ProposalStatusPending
	}
	if status != "all" &&
		status != api.ProposalStatusPending &&
		status != api.ProposalStatusApproved &&
		status != api.ProposalStatusRejected &&
		status != api.ProposalStatusWithdrawn {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_status")
		return
	}

	var entryID string
	if entryRef := strings.TrimSpace(q.Get("entryRef")); entryRef != "" {
		entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
		if errors.Is(err, api.ErrNotFound) {
			h.Responder.OK(w, r, []ProposalSummaryDTO{}, &transport.Meta{
				Page: &transport.PageMeta{Page: pg.Page, PageSize: pg.PageSize, Total: 0, HasMore: false},
			})
			return
		}
		if err != nil {
			h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
			return
		}
		entryID = entry.EntryID
	}

	var (
		rows  []api.Proposal
		total int64
		err   error
	)
	if adminStore, ok := h.Store.(adminWikiStore); ok {
		rows, total, err = adminStore.ListAllProposals(r.Context(), entryID, status, pg.Page, pg.PageSize)
	} else if entryID != "" {
		rows, total, err = h.Store.ListProposals(r.Context(), entryID, status, pg.Page, pg.PageSize)
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	accountIDs := make([]string, 0, len(rows))
	allTagIDs := make([]int64, 0, len(rows)*2)
	entryCache := make(map[string]api.Entry)
	for _, row := range rows {
		accountIDs = append(accountIDs, row.ProposerAccountID)
		allTagIDs = append(allTagIDs, row.ProposedTagIDs...)
		if row.EntryID != "" {
			if _, ok := entryCache[row.EntryID]; !ok {
				if e, eErr := h.Store.GetEntryByID(r.Context(), row.EntryID); eErr == nil {
					entryCache[row.EntryID] = e
				}
			}
		}
	}
	profiles := h.fetchProfileMap(r.Context(), accountIDs)
	tagCards := h.fetchTagCards(r.Context(), allTagIDs, transport.AcceptedLocales(r.Context()))

	items := make([]ProposalSummaryDTO, 0, len(rows))
	for _, row := range rows {
		dto := toProposalSummary(row, profiles, tagCards)
		if e, ok := entryCache[row.EntryID]; ok {
			dto.EntrySlug = e.Slug
			dto.EntryTitle = e.Title
			dto.CurrentRevision = e.CurrentRevision
			dto.IsStale = e.CurrentRevision != row.BaseRevision
		}
		items = append(items, dto)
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

func (h Handlers) adminApproveProposal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.requireEnabled(w, r)
	if !ok {
		return
	}
	proposalID := strings.TrimSpace(r.PathValue("proposalId"))
	if proposalID == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
		return
	}

	var in ApproveProposalRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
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
	if prop.Status != api.ProposalStatusPending {
		h.writeErr(w, r, http.StatusConflict, "wiki.proposal_not_pending")
		return
	}

	rendered, procErr := h.processor().Process(prop.ProposedBodyMarkdown, cfg.MaxBodyRunes)
	if procErr != nil {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_body")
		return
	}

	savedProp, savedEntry, savedRev, err := h.Store.ApproveProposal(r.Context(), api.ApproveProposalInput{
		ProposalID:        proposalID,
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
		ForceMerge:        in.ForceMerge,
		RenderedBodyHTML:  rendered.BodyHTML,
		RenderedTOC:       rendered.TOC,
		RenderedImageKeys: rendered.ImageKeys,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("wiki.admin.proposal_approve"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("wiki_proposal", proposalID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after atomic proposal approval commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		profiles := h.fetchProfileMap(r.Context(), []string{
			savedEntry.CreatorAccountID,
			savedEntry.LastEditorAccountID,
			savedProp.ProposerAccountID,
		})
		tagCards := h.fetchTagCards(r.Context(), savedEntry.TagIDs, transport.AcceptedLocales(r.Context()))
		h.Responder.OK(w, r, ApproveProposalResponseDTO{
			Proposal: toProposalSummary(savedProp, profiles, tagCards),
			Entry:    toEntryDetail(savedEntry, profiles, tagCards),
			Revision: toRevisionDetail(savedRev, profiles),
		})
	case errors.Is(err, api.ErrProposalNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on missing proposal approval attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when target entry no longer exists.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
	case errors.Is(err, api.ErrProposalNotPending):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on already-resolved proposal approvals.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "wiki.proposal_not_pending")
	case errors.Is(err, api.ErrRevisionConflict):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when optimistic revision check rejects a stale merge.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "wiki.revision_conflict")
	case errors.Is(err, api.ErrAssetOwnershipMismatch):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when asset ownership verification fails.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusForbidden, "wiki.asset_ownership_mismatch")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on storage failure during proposal approval.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	}
}

func (h Handlers) adminRejectProposal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	proposalID := strings.TrimSpace(r.PathValue("proposalId"))
	if proposalID == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
		return
	}

	var in RejectProposalRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reviewNote := strings.TrimSpace(in.ReviewNote)
	if utf8.RuneCountInString(reviewNote) > maxReviewNoteRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	saved, err := h.Store.RejectProposal(r.Context(), api.RejectProposalInput{
		ProposalID:        proposalID,
		ReviewerAccountID: p.AccountID,
		ReviewNote:        reviewNote,
		Now:               clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("wiki.admin.proposal_reject"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("wiki_proposal", proposalID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after proposal rejection commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		profiles := h.fetchProfileMap(r.Context(), []string{saved.ProposerAccountID})
		tagCards := h.fetchTagCards(r.Context(), saved.ProposedTagIDs, transport.AcceptedLocales(r.Context()))
		h.Responder.OK(w, r, toProposalSummary(saved, profiles, tagCards))
	case errors.Is(err, api.ErrProposalNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on missing proposal rejection attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.proposal_not_found")
	case errors.Is(err, api.ErrProposalNotPending):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on already-resolved proposal rejections.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "wiki.proposal_not_pending")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on storage failure during proposal rejection.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	}
}

func (h Handlers) adminRollbackEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	cfg, ok := h.requireEnabled(w, r)
	if !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	if entryRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}

	var in RollbackEntryRequest
	if !h.Responder.Decode(w, r, &in) {
		return
	}
	if in.TargetRevision <= 0 {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_revision")
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxChangeSummaryRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	entry, err := h.Store.GetEntryByRef(r.Context(), entryRef)
	if errors.Is(err, api.ErrNotFound) || (err == nil && entry.Status != api.StatusPublished) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	targetRev, err := h.Store.GetRevision(r.Context(), entry.EntryID, in.TargetRevision)
	if errors.Is(err, api.ErrRevisionNotFound) {
		h.writeErr(w, r, http.StatusNotFound, "wiki.revision_not_found")
		return
	}
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
		return
	}

	renderedHTML := targetRev.BodyHTML
	renderedTOC := targetRev.TOC
	imgKeys := targetRev.ImageKeys
	if renderedHTML == "" || len(renderedTOC) == 0 {
		if rendered, procErr := h.processor().Process(targetRev.BodyMarkdown, cfg.MaxBodyRunes); procErr == nil {
			if renderedHTML == "" {
				renderedHTML = rendered.BodyHTML
			}
			if len(renderedTOC) == 0 {
				renderedTOC = rendered.TOC
			}
			if len(imgKeys) == 0 {
				imgKeys = rendered.ImageKeys
			}
		}
	}

	savedEntry, savedRev, err := h.Store.RollbackEntry(r.Context(), api.RollbackEntryInput{
		EntryRef:         entry.EntryID,
		TargetRevision:   in.TargetRevision,
		ActorAccountID:   p.AccountID,
		ActorUID:         p.UID,
		Reason:           reason,
		RenderedBodyHTML: renderedHTML,
		RenderedTOC:      renderedTOC,
		ImageKeys:        imgKeys,
		Now:              clock.Now(h.Clock).UnixMilli(),
	})
	event := audit.Event{
		Action:  audit.Define("wiki.admin.rollback"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("wiki_entry", entry.EntryID),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after append-only rollback commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		profiles := h.fetchProfileMap(r.Context(), []string{savedEntry.CreatorAccountID, savedEntry.LastEditorAccountID})
		tagCards := h.fetchTagCards(r.Context(), savedEntry.TagIDs, transport.AcceptedLocales(r.Context()))
		h.Responder.OK(w, r, RollbackResponseDTO{
			Entry:    toEntryDetail(savedEntry, profiles, tagCards),
			Revision: toRevisionDetail(savedRev, profiles),
		})
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when entry disappears before rollback commit.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
	case errors.Is(err, api.ErrRevisionNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal when target revision is absent.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.revision_not_found")
	case errors.Is(err, api.ErrRevisionConflict):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on concurrent entry update conflict during rollback.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusConflict, "wiki.revision_conflict")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on storage failure during rollback.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	}
}

func (h Handlers) adminLockEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	if entryRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}
	var in LockEntryRequest
	if !decodeOptionalBody(h, w, r, &in) {
		return
	}
	reason := strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(reason) > maxLockReasonRunes {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "wiki.invalid_input")
		return
	}

	saved, err := h.Store.SetEntryLock(r.Context(), api.SetLockInput{
		EntryRef:       entryRef,
		Locked:         true,
		LockReason:     reason,
		ActorAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	objectRef := entryRef
	if err == nil && saved.EntryID != "" {
		objectRef = saved.EntryID
	}
	event := audit.Event{
		Action:  audit.Define("wiki.admin.lock"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("wiki_entry", objectRef),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after wiki entry lock commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		profiles := h.fetchProfileMap(r.Context(), []string{saved.CreatorAccountID, saved.LastEditorAccountID})
		tagCards := h.fetchTagCards(r.Context(), saved.TagIDs, transport.AcceptedLocales(r.Context()))
		h.Responder.OK(w, r, toEntryDetail(saved, profiles, tagCards))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on missing entry lock attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on storage failure during entry lock.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	}
}

func (h Handlers) adminUnlockEntry(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := h.requireEnabled(w, r); !ok {
		return
	}
	entryRef := strings.TrimSpace(r.PathValue("entryRef"))
	if entryRef == "" {
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
		return
	}

	saved, err := h.Store.SetEntryLock(r.Context(), api.SetLockInput{
		EntryRef:       entryRef,
		Locked:         false,
		ActorAccountID: p.AccountID,
		Now:            clock.Now(h.Clock).UnixMilli(),
	})
	objectRef := entryRef
	if err == nil && saved.EntryID != "" {
		objectRef = saved.EntryID
	}
	event := audit.Event{
		Action:  audit.Define("wiki.admin.unlock"),
		Actor:   audit.UUID(p.AccountID),
		Object:  audit.Ref("wiki_entry", objectRef),
		Outcome: audit.Succeeded,
	}
	switch {
	case err == nil:
		// Audit emission is non-fatal after wiki entry unlock commits.
		_ = audit.Emit(r.Context(), h.Audit, event)
		profiles := h.fetchProfileMap(r.Context(), []string{saved.CreatorAccountID, saved.LastEditorAccountID})
		tagCards := h.fetchTagCards(r.Context(), saved.TagIDs, transport.AcceptedLocales(r.Context()))
		h.Responder.OK(w, r, toEntryDetail(saved, profiles, tagCards))
	case errors.Is(err, api.ErrNotFound):
		event.Outcome = audit.Denied
		// Audit emission is non-fatal on missing entry unlock attempts.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusNotFound, "wiki.not_found")
	default:
		event.Outcome = audit.WriteFailure(err)
		// Audit emission is non-fatal on storage failure during entry unlock.
		_ = audit.Emit(r.Context(), h.Audit, event)
		h.writeErr(w, r, http.StatusServiceUnavailable, "wiki.service_unavailable")
	}
}
