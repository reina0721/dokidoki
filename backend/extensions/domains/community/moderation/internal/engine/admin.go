package engine

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

type adminModerationStore interface {
	ReopenCaseRecord(ctx context.Context, caseID, reviewerID, reason string, now int64) (api.ModerationCase, error)
	ListAdminJuryCases(ctx context.Context, status string, page, pageSize int) ([]api.JuryCase, int64, error)
	OverrideJuryCase(ctx context.Context, juryCaseID, finalVerdict string, now int64) (api.JuryCase, error)
	ListAdminCommunityNotes(ctx context.Context, status, targetType, query string, page, pageSize int) ([]api.CommunityNote, int64, error)
	OverrideCommunityNoteStatus(ctx context.Context, noteID, status string, now int64) (api.CommunityNote, error)
}

// ReopenCase reopens a resolved or dismissed moderation case for re-adjudication.
func (s *Service) ReopenCase(ctx context.Context, caseID, reviewerID, reason string, now int64) (api.ModerationCase, error) {
	if s.store == nil {
		return api.ModerationCase{}, api.ErrStorageUnavailable
	}
	as, ok := s.store.(adminModerationStore)
	if !ok {
		return api.ModerationCase{}, api.ErrStorageUnavailable
	}
	caseID = strings.TrimSpace(caseID)
	reviewerID = strings.TrimSpace(reviewerID)
	reason = strings.TrimSpace(reason)
	if caseID == "" || reviewerID == "" {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	reopened, err := as.ReopenCaseRecord(ctx, caseID, reviewerID, reason, now)
	if err != nil {
		s.emitAudit(ctx, auditCaseReopen, reviewerID, audit.Ref("moderation_case", caseID), audit.WriteFailure(err))
		return api.ModerationCase{}, err
	}
	_, _ = s.store.RecordAction(ctx, api.ModerationAction{
		CaseID:           reopened.CaseID,
		TargetType:       reopened.TargetType,
		TargetID:         reopened.TargetID,
		SubjectAccountID: reopened.SubjectAccountID,
		ActorAccountID:   reviewerID,
		Decision:         "reopen",
		Reason:           reason,
		CreatedAt:        now,
	})
	s.emitAudit(ctx, auditCaseReopen, reviewerID, audit.Ref("moderation_case", caseID), audit.Succeeded)
	return reopened, nil
}

// GetAppealContext loads the original penalty notice and linked moderation case snapshot for an appeal.
func (s *Service) GetAppealContext(ctx context.Context, appeal api.ModerationAppeal) (*api.PenaltyNotice, *content.ModerationSnapshot) {
	if s.store == nil || strings.TrimSpace(appeal.PenaltyID) == "" {
		return nil, nil
	}
	pen, err := s.store.GetPenaltyNotice(ctx, appeal.PenaltyID)
	if err != nil {
		return nil, nil
	}
	var snap *content.ModerationSnapshot
	if strings.TrimSpace(pen.CaseID) != "" {
		if c, cErr := s.store.GetCase(ctx, pen.CaseID); cErr == nil {
			cp := c.Snapshot
			snap = &cp
		}
	}
	return &pen, snap
}

// GetUserGovernance aggregates a user's credit score status, recent credit ledger,
// formal penalty notices, and capability restrictions for the moderation console.
func (s *Service) GetUserGovernance(ctx context.Context, accountID string, uid int64, now int64) (api.UserGovernanceSummary, error) {
	if s.store == nil {
		return api.UserGovernanceSummary{}, api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.UserGovernanceSummary{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	scoreStatus, err := s.GetCreditScoreStatus(ctx, accountID, uid, now)
	if err != nil {
		return api.UserGovernanceSummary{}, err
	}
	ledger, _, err := s.store.ListCreditLedger(ctx, accountID, 1, 20)
	if err != nil {
		return api.UserGovernanceSummary{}, err
	}
	penalties, _, err := s.store.ListPenaltyNotices(ctx, accountID, 1, 20)
	if err != nil {
		return api.UserGovernanceSummary{}, err
	}
	restrictions, err := s.store.ListCapabilityRestrictions(ctx, accountID, true, now)
	if err != nil {
		return api.UserGovernanceSummary{}, err
	}
	return api.UserGovernanceSummary{
		AccountID:    accountID,
		UID:          uid,
		CreditScore:  scoreStatus,
		CreditLedger: ledger,
		Penalties:    penalties,
		Restrictions: restrictions,
	}, nil
}

// ListAdminJuryCases returns persisted Discipline Jury cases for admin oversight.
func (s *Service) ListAdminJuryCases(ctx context.Context, status string, page, pageSize int) ([]api.JuryCase, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	as, ok := s.store.(adminModerationStore)
	if !ok {
		return nil, 0, api.ErrStorageUnavailable
	}
	st := strings.ToLower(strings.TrimSpace(status))
	if st != "" && st != "all" && st != api.JuryCaseOpen && st != api.JuryCaseSettled {
		return nil, 0, api.ErrInvalidInput
	}
	return as.ListAdminJuryCases(ctx, st, page, pageSize)
}

// OverrideJuryCase settles or overrides a Discipline Jury case administratively and reconciles target content.
func (s *Service) OverrideJuryCase(ctx context.Context, juryCaseID, verdict, note, actorID string, now int64) (api.JuryCase, error) {
	if s.store == nil {
		return api.JuryCase{}, api.ErrStorageUnavailable
	}
	as, ok := s.store.(adminModerationStore)
	if !ok {
		return api.JuryCase{}, api.ErrStorageUnavailable
	}
	juryCaseID = strings.TrimSpace(juryCaseID)
	verdict = strings.ToLower(strings.TrimSpace(verdict))
	note = strings.TrimSpace(note)
	actorID = strings.TrimSpace(actorID)
	if juryCaseID == "" || actorID == "" {
		return api.JuryCase{}, api.ErrInvalidInput
	}
	switch verdict {
	case api.JuryVerdictViolation, api.JuryVerdictNoViolation, api.JuryVerdictInconclusive:
	default:
		return api.JuryCase{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	updated, err := as.OverrideJuryCase(ctx, juryCaseID, verdict, now)
	if err != nil {
		s.emitAudit(ctx, auditJuryCaseOverride, actorID, audit.Ref("jury_case", juryCaseID), audit.WriteFailure(err))
		return api.JuryCase{}, err
	}
	reasonText := note
	if reasonText == "" {
		reasonText = "admin_jury_override:" + verdict
	}
	switch verdict {
	case api.JuryVerdictViolation:
		if handler, ok := s.targets.Get(updated.TargetType); ok && handler.Remove != nil {
			// Best-effort target removal: the authoritative jury override is already persisted and audited.
			_ = handler.Remove(ctx, updated.TargetID, actorID, reasonText)
		}
		if updated.SourceCaseID != "" {
			// Best-effort source case closure: the jury verdict remains valid even if the source case was already closed.
			_, _, _ = s.store.ResolveCaseRecord(ctx, updated.SourceCaseID, "jury:"+updated.JuryCaseID, api.DecisionRemoveContent, reasonText, "admin_jury_override", now)
		}
		// Best-effort moderation action ledger entry: primary audit trail is emitted below.
		_, _ = s.store.RecordAction(ctx, api.ModerationAction{
			CaseID:           updated.SourceCaseID,
			TargetType:       updated.TargetType,
			TargetID:         updated.TargetID,
			SubjectAccountID: updated.SubjectAccountID,
			ActorAccountID:   actorID,
			Decision:         api.DecisionRemoveContent,
			Reason:           reasonText,
			ViolationClause:  "admin_jury_override",
			CreatedAt:        now,
		})
	case api.JuryVerdictNoViolation:
		if handler, ok := s.targets.Get(updated.TargetType); ok && handler.Restore != nil {
			// Best-effort target restoration: the authoritative jury override is already persisted and audited.
			_ = handler.Restore(ctx, updated.TargetID, actorID, reasonText)
		}
		if updated.SourceCaseID != "" {
			// Best-effort source case dismissal: the jury verdict remains valid even if the source case was already closed.
			_, _, _ = s.store.ResolveCaseRecord(ctx, updated.SourceCaseID, "jury:"+updated.JuryCaseID, api.DecisionDismiss, reasonText, "", now)
		}
		// Best-effort moderation action ledger entry: primary audit trail is emitted below.
		_, _ = s.store.RecordAction(ctx, api.ModerationAction{
			CaseID:           updated.SourceCaseID,
			TargetType:       updated.TargetType,
			TargetID:         updated.TargetID,
			SubjectAccountID: updated.SubjectAccountID,
			ActorAccountID:   actorID,
			Decision:         api.DecisionDismiss,
			Reason:           reasonText,
			CreatedAt:        now,
		})
	}
	s.emitAudit(ctx, auditJuryCaseOverride, actorID, audit.Ref("jury_case", juryCaseID), audit.Succeeded)
	return updated, nil
}

// ListAdminCommunityNotes lists Community Notes across all targets for admin review.
func (s *Service) ListAdminCommunityNotes(ctx context.Context, status, targetType, query string, page, pageSize int) ([]api.CommunityNote, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	as, ok := s.store.(adminModerationStore)
	if !ok {
		return nil, 0, api.ErrStorageUnavailable
	}
	st := normalizeAdminNoteStatus(status)
	if strings.TrimSpace(status) != "" && st == "" && !strings.EqualFold(strings.TrimSpace(status), "all") {
		return nil, 0, api.ErrInvalidInput
	}
	return as.ListAdminCommunityNotes(ctx, st, strings.TrimSpace(targetType), strings.TrimSpace(query), page, pageSize)
}

// OverrideCommunityNote administratively overrides a Community Note's publication status.
func (s *Service) OverrideCommunityNote(ctx context.Context, noteID, status, reason, actorID string, now int64) (api.CommunityNote, error) {
	if s.store == nil {
		return api.CommunityNote{}, api.ErrStorageUnavailable
	}
	as, ok := s.store.(adminModerationStore)
	if !ok {
		return api.CommunityNote{}, api.ErrStorageUnavailable
	}
	noteID = strings.TrimSpace(noteID)
	normStatus := normalizeAdminNoteStatus(status)
	actorID = strings.TrimSpace(actorID)
	if noteID == "" || normStatus == "" || actorID == "" {
		return api.CommunityNote{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	updated, err := as.OverrideCommunityNoteStatus(ctx, noteID, normStatus, now)
	if err != nil {
		s.emitAudit(ctx, auditNoteOverride, actorID, audit.Ref("community_note", noteID), audit.WriteFailure(err))
		return api.CommunityNote{}, err
	}
	s.emitAudit(ctx, auditNoteOverride, actorID, audit.Ref("community_note", noteID), audit.Succeeded)
	return updated, nil
}

func normalizeAdminNoteStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case api.NoteStatusHelpful, "currently_rated_helpful":
		return api.NoteStatusHelpful
	case api.NoteStatusNotHelpful, "currently_rated_not_helpful":
		return api.NoteStatusNotHelpful
	case api.NoteStatusNeedsMoreRatings:
		return api.NoteStatusNeedsMoreRatings
	default:
		return ""
	}
}
