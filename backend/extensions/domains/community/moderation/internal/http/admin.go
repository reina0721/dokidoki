package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

type adminModerationEngine interface {
	ReopenCase(ctx context.Context, caseID, reviewerID, reason string, now int64) (api.ModerationCase, error)
	GetAppealContext(ctx context.Context, appeal api.ModerationAppeal) (*api.PenaltyNotice, *content.ModerationSnapshot)
	GetUserGovernance(ctx context.Context, accountID string, uid int64, now int64) (api.UserGovernanceSummary, error)
	ListAdminJuryCases(ctx context.Context, status string, page, pageSize int) ([]api.JuryCase, int64, error)
	OverrideJuryCase(ctx context.Context, juryCaseID, verdict, note, actorID string, now int64) (api.JuryCase, error)
	ListAdminCommunityNotes(ctx context.Context, status, targetType, query string, page, pageSize int) ([]api.CommunityNote, int64, error)
	OverrideCommunityNote(ctx context.Context, noteID, status, reason, actorID string, now int64) (api.CommunityNote, error)
}

func (h Handlers) adminReopenCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	var req ReopenCaseRequest
	if !h.decodeOptionalBody(w, r, &req) {
		return
	}
	reopened, err := eng.ReopenCase(r.Context(), r.PathValue("caseId"), p.AccountID, req.Reason, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCaseDTO(reopened))
}

func (h Handlers) adminGetUserGovernance(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	accountID, uid, ok := h.resolveUIDTarget(w, r, r.URL.Query().Get("accountId"))
	if !ok {
		return
	}
	summary, err := eng.GetUserGovernance(r.Context(), accountID, uid, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	ledger := make([]CreditLedgerEntryDTO, 0, len(summary.CreditLedger))
	for _, entry := range summary.CreditLedger {
		ledger = append(ledger, toCreditLedgerDTO(entry))
	}
	penalties := make([]PenaltyNoticeDTO, 0, len(summary.Penalties))
	for _, pen := range summary.Penalties {
		penalties = append(penalties, toPenaltyNoticeDTO(pen))
	}
	restrictions := make([]CapabilityRestrictionDTO, 0, len(summary.Restrictions))
	for _, restr := range summary.Restrictions {
		restrictions = append(restrictions, toCapabilityRestrictionDTO(restr, true))
	}
	h.Responder.OK(w, r, UserGovernanceDTO{
		AccountID: summary.AccountID,
		UID:       summary.UID,
		CreditScore: CreditScoreStatusDTO{
			Score:                   summary.CreditScore.Score,
			MinScore:                summary.CreditScore.MinScore,
			MaxScore:                summary.CreditScore.MaxScore,
			Standing:                summary.CreditScore.Standing,
			ActiveRestrictionsCount: summary.CreditScore.ActiveRestrictionsCount,
			LastPenaltyAt:           summary.CreditScore.LastPenaltyAt,
			LastRecoveryAt:          summary.CreditScore.LastRecoveryAt,
			NextRecoveryAt:          summary.CreditScore.NextRecoveryAt,
			UpdatedAt:               summary.CreditScore.UpdatedAt,
		},
		CreditLedger: ledger,
		Penalties:    penalties,
		Restrictions: restrictions,
	})
}

func (h Handlers) adminListJuryCases(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	rows, total, err := eng.ListAdminJuryCases(r.Context(), r.URL.Query().Get("status"), page, pageSize)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]JuryCaseAdminDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toJuryCaseAdminDTO(row))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminOverrideJuryCase(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	var req OverrideJuryCaseRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	updated, err := eng.OverrideJuryCase(r.Context(), r.PathValue("juryCaseId"), req.Verdict, req.Note, p.AccountID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toJuryCaseAdminDTO(updated))
}

func (h Handlers) adminListCommunityNotes(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	page, pageSize, ok := h.parseOffsetPage(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	rows, total, err := eng.ListAdminCommunityNotes(
		r.Context(),
		strings.TrimSpace(q.Get("status")),
		strings.TrimSpace(q.Get("targetType")),
		strings.TrimSpace(q.Get("q")),
		page,
		pageSize,
	)
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	items := make([]CommunityNoteDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toCommunityNoteDTO(row))
	}
	h.Responder.OK(w, r, items, pageMeta(page, pageSize, total))
}

func (h Handlers) adminOverrideCommunityNote(w http.ResponseWriter, r *http.Request, p access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	release, ok := h.admitWrite(w, r, p.AccountID, admission.Guarded)
	if !ok {
		return
	}
	defer release()

	eng, ok := h.Engine.(adminModerationEngine)
	if !ok {
		h.writeErr(w, r, http.StatusServiceUnavailable, "moderation.service_unavailable")
		return
	}
	var req OverrideCommunityNoteRequest
	if !h.Responder.Decode(w, r, &req) {
		return
	}
	updated, err := eng.OverrideCommunityNote(r.Context(), r.PathValue("noteId"), req.Status, req.Reason, p.AccountID, h.nowMillis())
	if err != nil {
		h.writeEngineErr(w, r, err)
		return
	}
	h.Responder.OK(w, r, toCommunityNoteDTO(updated))
}
