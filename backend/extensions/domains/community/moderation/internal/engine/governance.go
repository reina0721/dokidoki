package engine

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

const (
	maxAppealStatementRunes = 2000
	maxAppealEvidenceKeys   = 8
	dayMillis               = int64(24 * 60 * 60 * 1000)
)

// SetCapabilityRestriction applies a timed or permanent single-capability restriction,
// optionally deducts credit score, creates a formal penalty notice, and notifies the subject.
func (s *Service) SetCapabilityRestriction(ctx context.Context, in api.SetCapabilityRestrictionInput) (api.CapabilityRestriction, *api.PenaltyNotice, error) {
	if s.store == nil {
		return api.CapabilityRestriction{}, nil, api.ErrStorageUnavailable
	}
	accountID := strings.TrimSpace(in.AccountID)
	capability := strings.ToLower(strings.TrimSpace(in.Capability))
	reason := strings.TrimSpace(in.Reason)
	clause := strings.TrimSpace(in.ViolationClause)
	issuerID := strings.TrimSpace(in.IssuedBy)

	if accountID == "" || !api.ValidCapability(capability) || reason == "" {
		return api.CapabilityRestriction{}, nil, api.ErrInvalidInput
	}
	if in.DurationSeconds < 0 {
		return api.CapabilityRestriction{}, nil, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	var expiresAt *int64
	if in.DurationSeconds > 0 {
		ts := now + in.DurationSeconds*1000
		expiresAt = &ts
	}

	saved, err := s.store.UpsertCapabilityRestriction(ctx, api.CapabilityRestriction{
		AccountID:       accountID,
		UID:             in.UID,
		Capability:      capability,
		Reason:          reason,
		ViolationClause: clause,
		IssuedBy:        issuerID,
		IssuedAt:        now,
		ExpiresAt:       expiresAt,
	})
	if err != nil {
		s.emitAudit(ctx, auditCapabilitySet, issuerID, audit.Ref("account", accountID), audit.WriteFailure(err))
		return api.CapabilityRestriction{}, nil, err
	}

	appliedDelta := 0
	deduction := normalizeCreditDeduction(in.CreditDelta)
	cfg := s.settings(ctx)
	if deduction < 0 {
		_, entry, cErr := s.store.ApplyCreditDelta(
			ctx,
			accountID,
			in.UID,
			deduction,
			cfg.CreditInitialScore,
			cfg.CreditMinScore,
			cfg.CreditMaxScore,
			reason,
			"restriction",
			saved.RestrictionID,
			issuerID,
			true,
			false,
			now,
		)
		if cErr != nil {
			return api.CapabilityRestriction{}, nil, cErr
		}
		appliedDelta = entry.Delta
	}

	appealDeadline := now + int64(cfg.AppealWindowDays)*dayMillis
	penalty, pErr := s.store.CreatePenaltyNotice(ctx, api.PenaltyNotice{
		AccountID:            accountID,
		UID:                  in.UID,
		CaseID:               strings.TrimSpace(in.CaseID),
		TargetType:           strings.ToLower(strings.TrimSpace(in.TargetType)),
		TargetID:             strings.TrimSpace(in.TargetID),
		ViolationClause:      clause,
		Reason:               reason,
		Capability:           capability,
		RestrictionID:        saved.RestrictionID,
		RestrictionExpiresAt: saved.ExpiresAt,
		CreditDelta:          appliedDelta,
		AppealDeadline:       appealDeadline,
		Status:               api.PenaltyStatusActive,
		IssuedBy:             issuerID,
		CreatedAt:            now,
		UpdatedAt:            now,
	})
	var penaltyPtr *api.PenaltyNotice
	if pErr == nil {
		penaltyPtr = &penalty
		s.sendSystemNotice(
			ctx,
			accountID,
			"penalty",
			issuerID,
			in.IssuedByUID,
			"capability",
			capability,
			"Capability restriction issued",
			reason,
			"/me/penalties/"+penalty.PenaltyID,
		)
	}

	s.emitAudit(ctx, auditCapabilitySet, issuerID, audit.Ref("account", accountID), audit.Succeeded)
	return saved, penaltyPtr, nil
}

// RevokeCapabilityRestriction lifts an active single-capability restriction for an account.
func (s *Service) RevokeCapabilityRestriction(ctx context.Context, accountID, capability, actorID string, now int64) error {
	if s.store == nil {
		return api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	capability = strings.ToLower(strings.TrimSpace(capability))
	actorID = strings.TrimSpace(actorID)
	if accountID == "" || !api.ValidCapability(capability) {
		return api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	revoked, err := s.store.RevokeCapabilityRestriction(ctx, accountID, capability, actorID, now)
	if err != nil {
		s.emitAudit(ctx, auditCapabilityRevoke, actorID, audit.Ref("account", accountID), audit.WriteFailure(err))
		return err
	}
	if !revoked {
		return api.ErrNotFound
	}
	s.emitAudit(ctx, auditCapabilityRevoke, actorID, audit.Ref("account", accountID), audit.Succeeded)
	return nil
}

// ListCapabilityRestrictions lists active (or all) capability restrictions for an account.
func (s *Service) ListCapabilityRestrictions(ctx context.Context, accountID string, includeExpired bool, now int64) ([]api.CapabilityRestriction, error) {
	if s.store == nil {
		return nil, api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, api.ErrInvalidInput
	}
	return s.store.ListCapabilityRestrictions(ctx, accountID, includeExpired, s.nowMillis(now))
}

// CheckCapability checks whether an account is permitted to invoke one fine-grained capability.
func (s *Service) CheckCapability(ctx context.Context, accountID, capability string, now int64) (bool, string, *int64, error) {
	if s.store == nil {
		return true, "", nil, nil
	}
	accountID = strings.TrimSpace(accountID)
	capability = strings.ToLower(strings.TrimSpace(capability))
	if accountID == "" || capability == "" {
		return true, "", nil, nil
	}
	now = s.nowMillis(now)
	r, found, err := s.store.GetActiveCapabilityRestriction(ctx, accountID, capability, now)
	if err != nil {
		return false, "", nil, err
	}
	if !found || !r.IsActiveAt(now) {
		return true, "", nil, nil
	}
	return false, r.Reason, r.ExpiresAt, nil
}

// GetCreditScoreStatus returns the user's current credit score (applying eligible clean-period recovery),
// configured bounds, standing label, and next recovery timestamp.
func (s *Service) GetCreditScoreStatus(ctx context.Context, accountID string, uid int64, now int64) (api.CreditScoreStatus, error) {
	if s.store == nil {
		return api.CreditScoreStatus{}, api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.CreditScoreStatus{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	cfg := s.settings(ctx)

	cs, err := s.store.GetCreditScore(ctx, accountID, cfg.CreditInitialScore)
	if err != nil {
		return api.CreditScoreStatus{}, err
	}
	if cs.UID == 0 {
		cs.UID = uid
	}

	activeRestrictions, err := s.store.ListCapabilityRestrictions(ctx, accountID, false, now)
	if err != nil {
		return api.CreditScoreStatus{}, err
	}

	// Apply deterministic periodic clean-behavior credit recovery when eligible.
	recoveryWindowMs := int64(cfg.CreditRecoveryDays) * dayMillis
	anchor := cs.LastPenaltyAt
	if cs.LastRecoveryAt > anchor {
		anchor = cs.LastRecoveryAt
	}
	if cs.Score < cfg.CreditMaxScore && cfg.CreditRecoveryPoints > 0 && len(activeRestrictions) == 0 && anchor > 0 && now-anchor >= recoveryWindowMs {
		windows := int((now - anchor) / recoveryWindowMs)
		if windows > 0 {
			gain := windows * cfg.CreditRecoveryPoints
			if cs.Score+gain > cfg.CreditMaxScore {
				gain = cfg.CreditMaxScore - cs.Score
			}
			if gain > 0 {
				updated, _, rErr := s.store.ApplyCreditDelta(
					ctx,
					accountID,
					cs.UID,
					gain,
					cfg.CreditInitialScore,
					cfg.CreditMinScore,
					cfg.CreditMaxScore,
					"clean_period_recovery",
					"clean_recovery",
					accountID,
					"system",
					false,
					true,
					now,
				)
				if rErr == nil {
					cs = updated
					anchor = cs.LastRecoveryAt
				}
			}
		}
	}

	var nextRecoveryAt int64
	if cs.Score < cfg.CreditMaxScore && cfg.CreditRecoveryPoints > 0 && anchor > 0 {
		nextRecoveryAt = anchor + recoveryWindowMs
	}

	return api.CreditScoreStatus{
		AccountID:               cs.AccountID,
		UID:                     cs.UID,
		Score:                   cs.Score,
		MinScore:                cfg.CreditMinScore,
		MaxScore:                cfg.CreditMaxScore,
		Standing:                creditStanding(cs.Score),
		ActiveRestrictionsCount: len(activeRestrictions),
		LastPenaltyAt:           cs.LastPenaltyAt,
		LastRecoveryAt:          cs.LastRecoveryAt,
		NextRecoveryAt:          nextRecoveryAt,
		UpdatedAt:               cs.UpdatedAt,
	}, nil
}

// ListCreditLedger lists paginated credit score ledger entries for an account.
func (s *Service) ListCreditLedger(ctx context.Context, accountID string, page, pageSize int) ([]api.CreditLedgerEntry, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, 0, api.ErrInvalidInput
	}
	return s.store.ListCreditLedger(ctx, accountID, page, pageSize)
}

// AdjustCreditScore applies an administrative credit score delta bounded to [creditMinScore, creditMaxScore],
// appends an immutable ledger record, and optionally issues a formal penalty notice on deduction.
func (s *Service) AdjustCreditScore(ctx context.Context, in api.AdjustCreditInput) (api.CreditScore, api.CreditLedgerEntry, *api.PenaltyNotice, error) {
	if s.store == nil {
		return api.CreditScore{}, api.CreditLedgerEntry{}, nil, api.ErrStorageUnavailable
	}
	accountID := strings.TrimSpace(in.AccountID)
	reason := strings.TrimSpace(in.Reason)
	if accountID == "" || in.Delta == 0 || reason == "" {
		return api.CreditScore{}, api.CreditLedgerEntry{}, nil, api.ErrInvalidInput
	}
	now := s.nowMillis(in.Now)
	cfg := s.settings(ctx)
	refType := strings.TrimSpace(in.RefType)
	if refType == "" {
		refType = "admin_adjust"
	}
	refID := strings.TrimSpace(in.RefID)
	actorID := strings.TrimSpace(in.ActorAccountID)

	cs, entry, err := s.store.ApplyCreditDelta(
		ctx,
		accountID,
		in.UID,
		in.Delta,
		cfg.CreditInitialScore,
		cfg.CreditMinScore,
		cfg.CreditMaxScore,
		reason,
		refType,
		refID,
		actorID,
		in.Delta < 0,
		false,
		now,
	)
	if err != nil {
		s.emitAudit(ctx, auditCreditAdjust, actorID, audit.Ref("account", accountID), audit.WriteFailure(err))
		return api.CreditScore{}, api.CreditLedgerEntry{}, nil, err
	}

	var penaltyPtr *api.PenaltyNotice
	if in.Delta < 0 && in.IssuePenaltyNotice {
		appealDeadline := now + int64(cfg.AppealWindowDays)*dayMillis
		penalty, pErr := s.store.CreatePenaltyNotice(ctx, api.PenaltyNotice{
			AccountID:       accountID,
			UID:             in.UID,
			ViolationClause: strings.TrimSpace(in.ViolationClause),
			Reason:          reason,
			CreditDelta:     entry.Delta,
			AppealDeadline:  appealDeadline,
			Status:          api.PenaltyStatusActive,
			IssuedBy:        actorID,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
		if pErr == nil {
			penaltyPtr = &penalty
			s.sendSystemNotice(
				ctx,
				accountID,
				"penalty",
				actorID,
				in.ActorUID,
				"credit_score",
				penalty.PenaltyID,
				"Community credit score deduction",
				reason,
				"/me/penalties/"+penalty.PenaltyID,
			)
		}
	}

	s.emitAudit(ctx, auditCreditAdjust, actorID, audit.Ref("account", accountID), audit.Succeeded)
	return cs, entry, penaltyPtr, nil
}

// ListMyPenalties returns formal penalty notices issued to the caller.
func (s *Service) ListMyPenalties(ctx context.Context, accountID string, page, pageSize int) ([]api.PenaltyNotice, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	return s.store.ListPenaltyNotices(ctx, strings.TrimSpace(accountID), page, pageSize)
}

// SubmitAppeal submits an evidence-backed appeal against a formal penalty notice owned by the caller.
func (s *Service) SubmitAppeal(ctx context.Context, in api.SubmitAppealInput) (api.ModerationAppeal, error) {
	if s.store == nil {
		return api.ModerationAppeal{}, api.ErrStorageUnavailable
	}
	penaltyID := strings.TrimSpace(in.PenaltyID)
	accountID := strings.TrimSpace(in.AccountID)
	statement := strings.TrimSpace(in.Statement)
	if penaltyID == "" || accountID == "" || statement == "" || utf8.RuneCountInString(statement) > maxAppealStatementRunes {
		return api.ModerationAppeal{}, api.ErrInvalidInput
	}
	if len(in.EvidenceAssetKeys) > maxAppealEvidenceKeys {
		return api.ModerationAppeal{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	penalty, err := s.store.GetPenaltyNotice(ctx, penaltyID)
	if err != nil {
		return api.ModerationAppeal{}, err
	}
	if penalty.AccountID != accountID {
		return api.ModerationAppeal{}, api.ErrForbidden
	}
	if penalty.Status != api.PenaltyStatusActive {
		return api.ModerationAppeal{}, api.ErrInvalidState
	}
	if penalty.AppealDeadline > 0 && now > penalty.AppealDeadline {
		return api.ModerationAppeal{}, api.ErrAppealExpired
	}

	return s.store.CreateAppeal(ctx, api.ModerationAppeal{
		PenaltyID:         penaltyID,
		AccountID:         accountID,
		UID:               in.UID,
		Statement:         statement,
		EvidenceAssetKeys: cleanStringList(in.EvidenceAssetKeys, maxAppealEvidenceKeys),
		Status:            api.AppealStatusPending,
		CreatedAt:         now,
	})
}

// ListMyAppeals lists appeals submitted by the current user.
func (s *Service) ListMyAppeals(ctx context.Context, accountID string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	return s.store.ListMyAppeals(ctx, strings.TrimSpace(accountID), page, pageSize)
}

// ListAdminAppeals lists moderation appeals for admin review.
func (s *Service) ListAdminAppeals(ctx context.Context, status string, page, pageSize int) ([]api.ModerationAppeal, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" && status != api.AppealStatusPending && status != api.AppealStatusApproved && status != api.AppealStatusRejected {
		return nil, 0, api.ErrInvalidInput
	}
	return s.store.ListAdminAppeals(ctx, status, page, pageSize)
}

// ResolveAppeal approves or rejects a user's appeal. On approve, automatically restores
// deducted credit score, lifts capability restriction, calls ModerationTarget.Restore
// when applicable, marks the penalty overturned, emits static audit, and notifies appellant.
func (s *Service) ResolveAppeal(ctx context.Context, in api.ResolveAppealInput) (api.ModerationAppeal, error) {
	if s.store == nil {
		return api.ModerationAppeal{}, api.ErrStorageUnavailable
	}
	appealID := strings.TrimSpace(in.AppealID)
	reviewerID := strings.TrimSpace(in.ReviewerID)
	decision := strings.ToLower(strings.TrimSpace(in.Decision))
	note := strings.TrimSpace(in.ResolutionNote)
	if appealID == "" || reviewerID == "" || (decision != "approve" && decision != "reject") {
		return api.ModerationAppeal{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	targetStatus := api.AppealStatusRejected
	if decision == "approve" {
		targetStatus = api.AppealStatusApproved
	}

	resolved, err := s.store.ResolveAppealRecord(ctx, appealID, reviewerID, targetStatus, note, now)
	if err != nil {
		s.emitAudit(ctx, auditAppealResolve, reviewerID, audit.Ref("appeal", appealID), audit.WriteFailure(err))
		return api.ModerationAppeal{}, err
	}

	if targetStatus == api.AppealStatusApproved {
		penalty, pErr := s.store.GetPenaltyNotice(ctx, resolved.PenaltyID)
		if pErr == nil {
			// 1. Mark penalty notice overturned.
			_ = s.store.UpdatePenaltyStatus(ctx, penalty.PenaltyID, api.PenaltyStatusOverturned, now)

			// 2. Restore deducted credit score.
			if penalty.CreditDelta < 0 {
				cfg := s.settings(ctx)
				_, _, _ = s.store.ApplyCreditDelta(
					ctx,
					penalty.AccountID,
					penalty.UID,
					-penalty.CreditDelta,
					cfg.CreditInitialScore,
					cfg.CreditMinScore,
					cfg.CreditMaxScore,
					"appeal_approved_credit_restore",
					"appeal",
					appealID,
					reviewerID,
					false,
					false,
					now,
				)
			}

			// 3. Lift associated capability restriction.
			if penalty.Capability != "" {
				_, _ = s.store.RevokeCapabilityRestriction(ctx, penalty.AccountID, penalty.Capability, reviewerID, now)
			}

			// 4. Invoke ModerationTarget.Restore when applicable.
			if penalty.TargetType != "" && penalty.TargetID != "" {
				if handler, ok := s.targets.Get(penalty.TargetType); ok && handler.Restore != nil {
					if rErr := handler.Restore(ctx, penalty.TargetID, reviewerID, note); rErr != nil && s.logger != nil {
						s.logger.Warn("moderation appeal target restore failed", "appealId", appealID, "targetType", penalty.TargetType, "targetId", penalty.TargetID, "error", rErr)
					}
				}
			}
		}
	}

	s.emitAudit(ctx, auditAppealResolve, reviewerID, audit.Ref("appeal", appealID), audit.Succeeded)
	s.sendSystemNotice(
		ctx,
		resolved.AccountID,
		"appeal_result",
		reviewerID,
		in.ReviewerUID,
		"appeal",
		appealID,
		"Moderation appeal resolved",
		targetStatus,
		"/me/appeals",
	)
	return resolved, nil
}

// GetMonthlyTransparency computes a strictly non-PII public monthly governance report for YYYY-MM.
func (s *Service) GetMonthlyTransparency(ctx context.Context, month string) (api.MonthlyTransparencyReport, error) {
	if s.store == nil {
		return api.MonthlyTransparencyReport{}, api.ErrStorageUnavailable
	}
	month = strings.TrimSpace(month)
	if !api.ValidMonthFormat(month) {
		return api.MonthlyTransparencyReport{}, api.ErrInvalidInput
	}
	start, err := time.Parse("2006-01", month)
	if err != nil {
		return api.MonthlyTransparencyReport{}, api.ErrInvalidInput
	}
	startUTC := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC)
	endUTC := startUTC.AddDate(0, 1, 0)
	return s.store.AggregateMonthlyTransparency(ctx, month, startUTC.UnixMilli(), endUTC.UnixMilli())
}

func creditStanding(score int) string {
	switch {
	case score >= 90:
		return "excellent"
	case score >= 70:
		return "good"
	case score >= 40:
		return "warning"
	default:
		return "restricted"
	}
}
