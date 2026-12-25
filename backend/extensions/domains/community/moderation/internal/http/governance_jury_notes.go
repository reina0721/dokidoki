package httpapi

import (
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// --- 4. Fine-Grained Single-Capability Restrictions ---

func (h Handlers) adminListUserRestrictions(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	accountID, _, ok := h.resolveUIDTarget(w, r, r.URL.Query().Get("accountId"))
	if !ok {
		return
	}
	includeExpired := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("includeExpired")), "true")
	rows, err := h.Engine.ListCapabilityRestrictions(r.Context(), accountID, includeExpired, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]CapabilityRestrictionDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCapabilityRestrictionDTO(row, true))
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) checkGovernance(w http.ResponseWriter, r *http.Request, actorID string, uid int64, action string) bool {
	if h.Governance == nil {
		return true
	}
	violation, err := h.Governance.CheckTargetAction(r.Context(), actorID, uid, action)
	if err != nil {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return false
	}
	switch violation {
	case "":
		return true
	case "self_action_forbidden":
		h.writeErr(w, r, http.StatusConflict, "moderation.self_action_forbidden")
	case "privilege_hierarchy_denied":
		h.writeErr(w, r, http.StatusForbidden, "moderation.privilege_hierarchy_denied")
	case "admin_role_unassign_required":
		h.writeErr(w, r, http.StatusConflict, "moderation.admin_role_unassign_required")
	default:
		h.writeErr(w, r, http.StatusConflict, "moderation.self_action_forbidden")
	}
	return false
}

func (h Handlers) adminSetUserRestriction(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req SetCapabilityRestrictionRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	accountID, uid, ok := h.resolveUIDTarget(w, r, req.AccountID)
	if !ok {
		return
	}
	if !h.checkGovernance(w, r, p.AccountID, uid, "capability_restrict") {
		return
	}
	restr, penalty, err := h.Engine.SetCapabilityRestriction(r.Context(), api.SetCapabilityRestrictionInput{
		AccountID:       accountID,
		UID:             uid,
		Capability:      req.Capability,
		Reason:          req.Reason,
		ViolationClause: req.ViolationClause,
		DurationSeconds: req.DurationSeconds,
		CreditDelta:     req.CreditDelta,
		IssuedBy:        p.AccountID,
		IssuedByUID:     p.UID,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	var penDTO *PenaltyNoticeDTO
	if penalty != nil {
		dto := toPenaltyNoticeDTO(*penalty)
		penDTO = &dto
	}
	h.Responder.OK(w, r, SetCapabilityRestrictionDTO{
		Restriction: toCapabilityRestrictionDTO(restr, true),
		Penalty:     penDTO,
	})
}

func (h Handlers) adminRevokeUserRestriction(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	accountID, _, ok := h.resolveUIDTarget(w, r, r.URL.Query().Get("accountId"))
	if !ok {
		return
	}
	if err := h.Engine.RevokeCapabilityRestriction(r.Context(), accountID, r.PathValue("capability"), p.AccountID, h.nowMillis()); err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.NoContent(w, r)
}

func (h Handlers) listMyRestrictions(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	rows, err := h.Engine.ListCapabilityRestrictions(r.Context(), p.AccountID, false, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]CapabilityRestrictionDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCapabilityRestrictionDTO(row, false))
	}
	h.Responder.OK(w, r, items)
}

// --- 5. Credit Score, Ledger, Penalties, Appeals & Monthly Transparency ---

func (h Handlers) getMyCreditScore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	st, err := h.Engine.GetCreditScoreStatus(r.Context(), p.AccountID, p.UID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, CreditScoreStatusDTO{
		Score:                   st.Score,
		MinScore:                st.MinScore,
		MaxScore:                st.MaxScore,
		Standing:                st.Standing,
		ActiveRestrictionsCount: st.ActiveRestrictionsCount,
		LastPenaltyAt:           st.LastPenaltyAt,
		LastRecoveryAt:          st.LastRecoveryAt,
		NextRecoveryAt:          st.NextRecoveryAt,
		UpdatedAt:               st.UpdatedAt,
	})
}

func (h Handlers) listMyCreditLedger(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := h.Engine.ListCreditLedger(r.Context(), p.AccountID, page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]CreditLedgerEntryDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCreditLedgerDTO(row))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminAdjustCreditScore(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req AdjustCreditScoreRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	accountID, uid, ok := h.resolveUIDTarget(w, r, req.AccountID)
	if !ok {
		return
	}
	if req.Delta < 0 && !h.checkGovernance(w, r, p.AccountID, uid, "credit_deduct") {
		return
	}
	issuePenalty := req.Delta < 0
	if req.IssuePenaltyNotice != nil {
		issuePenalty = *req.IssuePenaltyNotice
	}
	cs, entry, penalty, err := h.Engine.AdjustCreditScore(r.Context(), api.AdjustCreditInput{
		AccountID:          accountID,
		UID:                uid,
		Delta:              req.Delta,
		Reason:             req.Reason,
		ViolationClause:    req.ViolationClause,
		ActorAccountID:     p.AccountID,
		ActorUID:           p.UID,
		IssuePenaltyNotice: issuePenalty,
		Now:                h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	var penDTO *PenaltyNoticeDTO
	if penalty != nil {
		dto := toPenaltyNoticeDTO(*penalty)
		penDTO = &dto
	}
	h.Responder.OK(w, r, AdjustCreditScoreDTO{
		AccountID: cs.AccountID,
		UID:       cs.UID,
		Score:     cs.Score,
		Ledger:    toCreditLedgerDTO(entry),
		Penalty:   penDTO,
	})
}

func (h Handlers) listMyPenalties(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := h.Engine.ListMyPenalties(r.Context(), p.AccountID, page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]PenaltyNoticeDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPenaltyNoticeDTO(row))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) submitAppeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	var req SubmitAppealRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	appeal, err := h.Engine.SubmitAppeal(r.Context(), api.SubmitAppealInput{
		PenaltyID:         req.PenaltyID,
		AccountID:         p.AccountID,
		UID:               p.UID,
		Statement:         req.Statement,
		EvidenceAssetKeys: req.EvidenceAssetKeys,
		Now:               h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toAppealDTO(appeal, false))
}

func (h Handlers) listMyAppeals(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := h.Engine.ListMyAppeals(r.Context(), p.AccountID, page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]AppealDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAppealDTO(row, false))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminListAppeals(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := h.Engine.ListAdminAppeals(r.Context(), r.URL.Query().Get("status"), page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]AppealDTO, 0, len(rows))
	ctxLoader, hasCtx := h.Engine.(adminModerationEngine)
	for _, row := range rows {
		dto := toAppealDTO(row, true)
		if hasCtx {
			pen, snap := ctxLoader.GetAppealContext(r.Context(), row)
			if pen != nil {
				pDTO := toPenaltyNoticeDTO(*pen)
				dto.Penalty = &pDTO
				dto.CaseID = pen.CaseID
			}
			if snap != nil {
				sDTO := toSnapshotDTO(*snap)
				dto.CaseSnapshot = &sDTO
			}
		}
		items = append(items, dto)
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminResolveAppeal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req ResolveAppealRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	resolved, err := h.Engine.ResolveAppeal(r.Context(), api.ResolveAppealInput{
		AppealID:       r.PathValue("appealId"),
		ReviewerID:     p.AccountID,
		ReviewerUID:    p.UID,
		Decision:       req.Decision,
		ResolutionNote: req.ResolutionNote,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toAppealDTO(resolved, true))
}

func (h Handlers) getMonthlyTransparency(w http.ResponseWriter, r *http.Request, _ *access.Principal) {
	month := strings.TrimSpace(r.PathValue("month"))
	if !api.ValidMonthFormat(month) {
		h.writeErr(w, r, http.StatusUnprocessableEntity, "moderation.invalid_month")
		return
	}
	report, err := h.Engine.GetMonthlyTransparency(r.Context(), month)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	h.Responder.OK(w, r, toTransparencyDTO(report))
}

// --- 6. Crowdsourced Discipline Jury ---

func (h Handlers) applyJury(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	summary, err := h.Engine.ApplyJury(r.Context(), p.AccountID, p.UID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toJuryStatusDTO(summary))
}

func (h Handlers) getMyJuryStatus(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	summary, err := h.Engine.GetJuryStatus(r.Context(), p.AccountID, p.UID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toJuryStatusDTO(summary))
}

func (h Handlers) adminCreateJuryCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	var req CreateJuryCaseRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	jc, err := h.Engine.CreateJuryCase(r.Context(), api.CreateJuryCaseInput{
		SourceCaseID:   req.CaseID,
		TargetType:     req.TargetType,
		TargetID:       req.TargetID,
		Title:          req.Title,
		Body:           req.Body,
		ContextText:    req.ContextText,
		ReasonCategory: req.ReasonCategory,
		ActorID:        p.AccountID,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toJuryCasePublicDTO(jc))
}

func (h Handlers) nextJuryCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	jc, err := h.Engine.NextJuryCase(r.Context(), p.AccountID, p.UID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	if jc == nil {
		h.Responder.OK(w, r, nil)
		return
	}
	h.Responder.OK(w, r, toJuryCasePublicDTO(*jc))
}

func (h Handlers) voteJuryCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	var req CastJuryVoteRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	out, err := h.Engine.VoteJuryCase(r.Context(), api.CastJuryVoteInput{
		JuryCaseID:     r.PathValue("juryCaseId"),
		JurorAccountID: p.AccountID,
		JurorUID:       p.UID,
		Verdict:        req.Verdict,
		ReasonTag:      req.ReasonTag,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, CastJuryVoteDTO{
		VoteID:  out.Vote.VoteID,
		Verdict: out.Vote.Verdict,
		Settled: out.Settled,
		Case:    toJuryCasePublicDTO(out.Case),
	})
}

// --- 7. Community Notes & Cross-Perspective Bridging Consensus ---

func (h Handlers) createCommunityNote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	var req CreateCommunityNoteRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	note, err := h.Engine.CreateCommunityNote(r.Context(), api.CreateCommunityNoteInput{
		TargetType:      req.TargetType,
		TargetRef:       req.TargetRef,
		AuthorAccountID: p.AccountID,
		AuthorUID:       p.UID,
		Summary:         req.Summary,
		Classification:  req.Classification,
		Sources:         req.Sources,
		Now:             h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, toCommunityNoteDTO(note))
}

func (h Handlers) listCommunityNotes(w http.ResponseWriter, r *http.Request, p *access.Principal) {
	includePending := false
	if p != nil && strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("includePending")), "true") {
		includePending = true
	}
	notes, err := h.Engine.ListCommunityNotes(r.Context(), r.PathValue("targetType"), r.PathValue("targetRef"), includePending)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]CommunityNoteDTO, 0, len(notes))
	for _, n := range notes {
		items = append(items, toCommunityNoteDTO(n))
	}
	if includePending {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	h.Responder.OK(w, r, items)
}

func (h Handlers) rateCommunityNote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Interaction)
	if !ok {
		return
	}
	defer release()

	var req RateCommunityNoteRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	out, err := h.Engine.RateCommunityNote(r.Context(), api.RateCommunityNoteInput{
		NoteID:         r.PathValue("noteId"),
		RaterAccountID: p.AccountID,
		Helpfulness:    req.Helpfulness,
		Tags:           req.Tags,
		Now:            h.nowMillis(),
	})
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.Created(w, r, RateCommunityNoteDTO{
		RatingID:    out.Rating.RatingID,
		Helpfulness: out.Rating.Helpfulness,
		Note:        toCommunityNoteDTO(out.Note),
	})
}
