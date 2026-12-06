package engine

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

const (
	maxReportDescRunes     = 1000
	maxReportEvidenceKeys  = 8
	maxQADrawLimit         = 100
	escalationPriorityBump = 50
)

// SubmitReport checks the caller's "report" capability, freezes an immutable target snapshot
// via moderation.targets@1, merges into an existing open case (enforcing unique reporter),
// and auto-escalates priority when reportCount crosses escalationThreshold.
func (s *Service) SubmitReport(ctx context.Context, in api.SubmitReportInput) (api.SubmitReportOutcome, error) {
	if s.store == nil {
		return api.SubmitReportOutcome{}, api.ErrStorageUnavailable
	}
	reporterID := strings.TrimSpace(in.ReporterAccountID)
	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	targetID := strings.TrimSpace(in.TargetID)
	reasonCat := strings.ToLower(strings.TrimSpace(in.ReasonCategory))
	desc := strings.TrimSpace(in.Description)

	if reporterID == "" || targetType == "" || targetID == "" || !api.ValidReportReason(reasonCat) {
		return api.SubmitReportOutcome{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(desc) > maxReportDescRunes || len(in.EvidenceKeys) > maxReportEvidenceKeys {
		return api.SubmitReportOutcome{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	allowed, _, _, err := s.CheckCapability(ctx, reporterID, api.CapReport, now)
	if err != nil {
		return api.SubmitReportOutcome{}, err
	}
	if !allowed {
		return api.SubmitReportOutcome{}, api.ErrCapabilityDenied
	}

	snapshot := content.ModerationSnapshot{
		TargetType: targetType,
		TargetID:   targetID,
	}
	if handler, ok := s.targets.Get(targetType); ok && handler.Snapshot != nil {
		snap, found, snapErr := handler.Snapshot(ctx, targetID)
		if snapErr != nil {
			return api.SubmitReportOutcome{}, snapErr
		}
		if !found {
			return api.SubmitReportOutcome{}, api.ErrTargetNotFound
		}
		if snap.TargetType == "" {
			snap.TargetType = targetType
		}
		if snap.TargetID == "" {
			snap.TargetID = targetID
		}
		snapshot = snap
	}

	cfg := s.settings(ctx)
	report := api.UserReport{
		ReporterAccountID: reporterID,
		ReporterUID:       in.ReporterUID,
		TargetType:        targetType,
		TargetID:          targetID,
		ReasonCategory:    reasonCat,
		Description:       desc,
		EvidenceKeys:      cleanStringList(in.EvidenceKeys, maxReportEvidenceKeys),
		CreatedAt:         now,
	}
	return s.store.SubmitReportAndMergeCase(
		ctx,
		report,
		snapshot,
		api.BasePriorityForReason(reasonCat),
		cfg.EscalationThreshold,
		now,
	)
}

// ListMyReports lists the current user's submitted reports joined with case resolution receipts.
func (s *Service) ListMyReports(ctx context.Context, reporterAccountID, status string, page, pageSize int) ([]api.UserReportWithReceipt, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" && !api.ValidCaseStatus(status) {
		return nil, 0, api.ErrInvalidInput
	}
	return s.store.ListMyReports(ctx, strings.TrimSpace(reporterAccountID), status, page, pageSize)
}

// ListCases returns paginated moderation cases sorted by priority or recency.
func (s *Service) ListCases(ctx context.Context, q api.CaseQuery) ([]api.ModerationCase, int64, error) {
	if s.store == nil {
		return nil, 0, api.ErrStorageUnavailable
	}
	q.Status = strings.ToLower(strings.TrimSpace(q.Status))
	if q.Status != "" && !api.ValidCaseStatus(q.Status) {
		return nil, 0, api.ErrInvalidInput
	}
	q.TargetType = strings.ToLower(strings.TrimSpace(q.TargetType))
	q.Sort = strings.ToLower(strings.TrimSpace(q.Sort))
	if q.Sort == "" {
		q.Sort = "priority"
	}
	if q.Sort != "priority" && q.Sort != "latest" {
		return nil, 0, api.ErrInvalidInput
	}
	return s.store.ListCases(ctx, q)
}

// GetCaseDetail returns a full case with its frozen snapshot, merged reports, and action history.
func (s *Service) GetCaseDetail(ctx context.Context, caseID string) (api.CaseDetail, error) {
	if s.store == nil {
		return api.CaseDetail{}, api.ErrStorageUnavailable
	}
	caseID = strings.TrimSpace(caseID)
	if caseID == "" {
		return api.CaseDetail{}, api.ErrInvalidInput
	}
	return s.store.GetCaseDetail(ctx, caseID)
}

// ClaimCase acquires an atomic reviewer lease lock bounded by caseLeaseMinutes from runtimecfg.
func (s *Service) ClaimCase(ctx context.Context, caseID, reviewerID string, now int64) (api.ModerationCase, error) {
	if s.store == nil {
		return api.ModerationCase{}, api.ErrStorageUnavailable
	}
	caseID = strings.TrimSpace(caseID)
	reviewerID = strings.TrimSpace(reviewerID)
	if caseID == "" || reviewerID == "" {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	cfg := s.settings(ctx)
	leaseTTLMs := int64(cfg.CaseLeaseMinutes) * 60 * 1000
	claimed, err := s.store.ClaimCaseLease(ctx, caseID, reviewerID, leaseTTLMs, now)
	if err != nil {
		s.emitAudit(ctx, auditCaseClaim, reviewerID, audit.Ref("moderation_case", caseID), audit.WriteFailure(err))
		return api.ModerationCase{}, err
	}
	s.emitAudit(ctx, auditCaseClaim, reviewerID, audit.Ref("moderation_case", caseID), audit.Succeeded)
	return claimed, nil
}

// ReleaseCase releases an active reviewer lease cleanly back to the open priority queue.
func (s *Service) ReleaseCase(ctx context.Context, caseID, reviewerID string, now int64) (api.ModerationCase, error) {
	if s.store == nil {
		return api.ModerationCase{}, api.ErrStorageUnavailable
	}
	caseID = strings.TrimSpace(caseID)
	reviewerID = strings.TrimSpace(reviewerID)
	if caseID == "" || reviewerID == "" {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	released, err := s.store.ReleaseCaseLease(ctx, caseID, reviewerID, now)
	if err != nil {
		s.emitAudit(ctx, auditCaseRelease, reviewerID, audit.Ref("moderation_case", caseID), audit.WriteFailure(err))
		return api.ModerationCase{}, err
	}
	s.emitAudit(ctx, auditCaseRelease, reviewerID, audit.Ref("moderation_case", caseID), audit.Succeeded)
	return released, nil
}

// ResolveCase executes the adjudication decision (dismiss / remove_content / restrict_capability / deduct_credit),
// invokes moderation.targets@1 when removing content, logs immutable moderation-actions, emits static audit,
// issues penalty notices, and notifies both reporters and the subject account via optional notifications.inbox@1.
func (s *Service) ResolveCase(ctx context.Context, in api.ResolveCaseInput) (api.ModerationCase, error) {
	if s.store == nil {
		return api.ModerationCase{}, api.ErrStorageUnavailable
	}
	caseID := strings.TrimSpace(in.CaseID)
	reviewerID := strings.TrimSpace(in.ReviewerID)
	decision := strings.ToLower(strings.TrimSpace(in.Decision))
	reason := strings.TrimSpace(in.Reason)
	clause := strings.TrimSpace(in.ViolationClause)
	capability := strings.ToLower(strings.TrimSpace(in.Capability))

	if caseID == "" || reviewerID == "" || !api.ValidDecision(decision) {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	if decision == api.DecisionRestrictCapability && !api.ValidCapability(capability) {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	if capability != "" && !api.ValidCapability(capability) {
		return api.ModerationCase{}, api.ErrInvalidInput
	}
	creditDeduction := normalizeCreditDeduction(in.CreditDelta)
	if decision == api.DecisionDeductCredit && creditDeduction == 0 {
		return api.ModerationCase{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	existing, err := s.store.GetCase(ctx, caseID)
	if err != nil {
		return api.ModerationCase{}, err
	}
	if existing.Status == api.CaseStatusResolved || existing.Status == api.CaseStatusDismissed {
		return api.ModerationCase{}, api.ErrInvalidState
	}
	if existing.LeasedBy != "" && existing.LeasedBy != reviewerID && existing.LeaseExpiresAt > now {
		return api.ModerationCase{}, api.ErrLeaseConflict
	}

	// Execute content removal via polymorphic moderation.targets@1 before marking case resolved.
	if decision == api.DecisionRemoveContent {
		if handler, ok := s.targets.Get(existing.TargetType); ok && handler.Remove != nil {
			if err := handler.Remove(ctx, existing.TargetID, reviewerID, reason); err != nil {
				s.emitAudit(ctx, auditCaseResolve, reviewerID, targetAuditRef(existing.TargetType, existing.TargetID), audit.Failed)
				return api.ModerationCase{}, err
			}
		}
	}

	resolved, reporterIDs, err := s.store.ResolveCaseRecord(ctx, caseID, reviewerID, decision, reason, clause, now)
	if err != nil {
		s.emitAudit(ctx, auditCaseResolve, reviewerID, audit.Ref("moderation_case", caseID), audit.WriteFailure(err))
		return api.ModerationCase{}, err
	}

	subjectID := strings.TrimSpace(resolved.SubjectAccountID)
	if subjectID == "" {
		subjectID = strings.TrimSpace(resolved.Snapshot.AuthorAccountID)
	}
	subjectUID := resolved.SubjectUID
	if subjectUID == 0 {
		subjectUID = resolved.Snapshot.AuthorUID
	}

	var appliedRestrictionID string
	var appliedRestrictionExpires *int64
	appliedCreditDelta := 0

	if subjectID != "" && decision != api.DecisionDismiss {
		if decision == api.DecisionRestrictCapability || capability != "" {
			var exp *int64
			if in.DurationSeconds > 0 {
				ts := now + in.DurationSeconds*1000
				exp = &ts
			}
			savedRestr, rErr := s.store.UpsertCapabilityRestriction(ctx, api.CapabilityRestriction{
				AccountID:       subjectID,
				UID:             subjectUID,
				Capability:      capability,
				Reason:          reason,
				ViolationClause: clause,
				IssuedBy:        reviewerID,
				IssuedAt:        now,
				ExpiresAt:       exp,
			})
			if rErr != nil {
				return api.ModerationCase{}, rErr
			}
			appliedRestrictionID = savedRestr.RestrictionID
			appliedRestrictionExpires = savedRestr.ExpiresAt
		}

		if creditDeduction < 0 {
			cfg := s.settings(ctx)
			_, entry, cErr := s.store.ApplyCreditDelta(
				ctx,
				subjectID,
				subjectUID,
				creditDeduction,
				cfg.CreditInitialScore,
				cfg.CreditMinScore,
				cfg.CreditMaxScore,
				reason,
				"case",
				caseID,
				reviewerID,
				true,
				false,
				now,
			)
			if cErr != nil {
				return api.ModerationCase{}, cErr
			}
			appliedCreditDelta = entry.Delta
		}

		cfg := s.settings(ctx)
		appealDeadline := now + int64(cfg.AppealWindowDays)*24*60*60*1000
		penalty, pErr := s.store.CreatePenaltyNotice(ctx, api.PenaltyNotice{
			AccountID:            subjectID,
			UID:                  subjectUID,
			CaseID:               caseID,
			TargetType:           resolved.TargetType,
			TargetID:             resolved.TargetID,
			ViolationClause:      clause,
			Reason:               reason,
			Capability:           capability,
			RestrictionID:        appliedRestrictionID,
			RestrictionExpiresAt: appliedRestrictionExpires,
			CreditDelta:          appliedCreditDelta,
			AppealDeadline:       appealDeadline,
			Status:               api.PenaltyStatusActive,
			IssuedBy:             reviewerID,
			CreatedAt:            now,
			UpdatedAt:            now,
		})
		if pErr == nil {
			s.sendSystemNotice(
				ctx,
				subjectID,
				"penalty",
				reviewerID,
				in.ReviewerUID,
				resolved.TargetType,
				resolved.TargetID,
				"Moderation penalty notice",
				reason,
				"/me/penalties/"+penalty.PenaltyID,
			)
		}
	}

	_, _ = s.store.RecordAction(ctx, api.ModerationAction{
		CaseID:           caseID,
		TargetType:       resolved.TargetType,
		TargetID:         resolved.TargetID,
		SubjectAccountID: subjectID,
		ActorAccountID:   reviewerID,
		Decision:         decision,
		Reason:           reason,
		ViolationClause:  clause,
		Capability:       capability,
		DurationSeconds:  in.DurationSeconds,
		CreditDelta:      appliedCreditDelta,
		CreatedAt:        now,
	})

	s.emitAudit(ctx, auditCaseResolve, reviewerID, targetAuditRef(resolved.TargetType, resolved.TargetID), audit.Succeeded)

	// Notify all contributing reporters with resolution receipt.
	for _, repID := range reporterIDs {
		s.sendSystemNotice(
			ctx,
			repID,
			"report_receipt",
			reviewerID,
			in.ReviewerUID,
			resolved.TargetType,
			resolved.TargetID,
			"Report review completed",
			decision,
			"/me/reports",
		)
	}

	return resolved, nil
}

// BatchResolveCases resolves a bounded batch of moderation cases sequentially,
// recording per-case machine error codes without aborting valid siblings.
func (s *Service) BatchResolveCases(ctx context.Context, caseIDs []string, base api.ResolveCaseInput) (api.BatchResolveOutcome, error) {
	if s.store == nil {
		return api.BatchResolveOutcome{}, api.ErrStorageUnavailable
	}
	cleanIDs := cleanStringList(caseIDs, 0)
	if len(cleanIDs) == 0 {
		return api.BatchResolveOutcome{}, api.ErrInvalidInput
	}
	cfg := s.settings(ctx)
	if len(cleanIDs) > cfg.BatchResolveMaxItems {
		return api.BatchResolveOutcome{}, api.ErrLimitExceeded
	}
	if !api.ValidDecision(strings.ToLower(strings.TrimSpace(base.Decision))) {
		return api.BatchResolveOutcome{}, api.ErrInvalidInput
	}
	out := api.BatchResolveOutcome{
		Succeeded: make([]api.ModerationCase, 0, len(cleanIDs)),
		Failed:    make([]api.BatchResolveFailure, 0),
	}
	for _, cid := range cleanIDs {
		req := base
		req.CaseID = cid
		resolved, err := s.ResolveCase(ctx, req)
		if err != nil {
			out.Failed = append(out.Failed, api.BatchResolveFailure{
				CaseID: cid,
				Code:   errorToMachineCode(err),
			})
			continue
		}
		out.Succeeded = append(out.Succeeded, resolved)
	}
	return out, nil
}

// DrawQASamples randomly draws unsampled resolved/dismissed cases according to qaSamplingRate.
func (s *Service) DrawQASamples(ctx context.Context, reviewerAccountID string, overrideRate *float64, limit int, actorID string, now int64) ([]api.QASample, error) {
	if s.store == nil {
		return nil, api.ErrStorageUnavailable
	}
	cfg := s.settings(ctx)
	rate := cfg.QASamplingRate
	if overrideRate != nil {
		if *overrideRate <= 0 || *overrideRate > 1.0 {
			return nil, api.ErrInvalidInput
		}
		rate = *overrideRate
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > maxQADrawLimit {
		limit = maxQADrawLimit
	}
	now = s.nowMillis(now)

	candidates, err := s.store.ListUnsampledResolvedCases(ctx, strings.TrimSpace(reviewerAccountID), limit*4)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return []api.QASample{}, nil
	}

	picked := make([]api.QASample, 0, limit)
	for _, c := range candidates {
		if len(picked) >= limit {
			break
		}
		if rate >= 1.0 || s.randFloat64() < rate {
			picked = append(picked, api.QASample{
				CaseID:           c.CaseID,
				OriginalReviewer: c.ResolvedBy,
				OriginalDecision: c.Decision,
				TargetType:       c.TargetType,
				TargetID:         c.TargetID,
				Status:           api.QAStatusPending,
				DrawnAt:          now,
			})
		}
	}
	if len(picked) == 0 {
		return []api.QASample{}, nil
	}
	inserted, err := s.store.InsertQASamples(ctx, picked)
	if err != nil {
		s.emitAudit(ctx, auditQADraw, actorID, audit.Ref("qa_sample", "draw"), audit.WriteFailure(err))
		return nil, err
	}
	s.emitAudit(ctx, auditQADraw, actorID, audit.Ref("qa_sample", "draw"), audit.Succeeded)
	return inserted, nil
}

// ListQASamples returns paginated QA audit samples alongside reviewer accuracy metrics.
func (s *Service) ListQASamples(ctx context.Context, q api.QASampleQuery) ([]api.QASample, int64, api.ReviewerQAStats, error) {
	if s.store == nil {
		return nil, 0, api.ReviewerQAStats{}, api.ErrStorageUnavailable
	}
	q.Status = strings.ToLower(strings.TrimSpace(q.Status))
	if q.Status != "" && q.Status != api.QAStatusPending && q.Status != api.QAStatusReviewed {
		return nil, 0, api.ReviewerQAStats{}, api.ErrInvalidInput
	}
	q.Verdict = strings.ToLower(strings.TrimSpace(q.Verdict))
	if q.Verdict != "" && !api.ValidQAVerdict(q.Verdict) {
		return nil, 0, api.ReviewerQAStats{}, api.ErrInvalidInput
	}
	q.OriginalReviewer = strings.TrimSpace(q.OriginalReviewer)

	samples, total, err := s.store.ListQASamples(ctx, q)
	if err != nil {
		return nil, 0, api.ReviewerQAStats{}, err
	}
	stats, err := s.store.GetReviewerQAStats(ctx, q.OriginalReviewer)
	if err != nil {
		return nil, 0, api.ReviewerQAStats{}, err
	}
	return samples, total, stats, nil
}

// ReviewQASample marks a QA sample accurate or overturned and recomputes reviewer accuracy.
func (s *Service) ReviewQASample(ctx context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (api.QASample, api.ReviewerQAStats, error) {
	if s.store == nil {
		return api.QASample{}, api.ReviewerQAStats{}, api.ErrStorageUnavailable
	}
	sampleID = strings.TrimSpace(sampleID)
	qaReviewerID = strings.TrimSpace(qaReviewerID)
	verdict = strings.ToLower(strings.TrimSpace(verdict))
	if sampleID == "" || qaReviewerID == "" || !api.ValidQAVerdict(verdict) {
		return api.QASample{}, api.ReviewerQAStats{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	updated, err := s.store.ReviewQASample(ctx, sampleID, qaReviewerID, verdict, strings.TrimSpace(note), now)
	if err != nil {
		s.emitAudit(ctx, auditQAReview, qaReviewerID, audit.Ref("qa_sample", sampleID), audit.WriteFailure(err))
		return api.QASample{}, api.ReviewerQAStats{}, err
	}
	s.emitAudit(ctx, auditQAReview, qaReviewerID, audit.Ref("qa_sample", sampleID), audit.Succeeded)
	stats, err := s.store.GetReviewerQAStats(ctx, updated.OriginalReviewer)
	if err != nil {
		return updated, api.ReviewerQAStats{}, err
	}
	return updated, stats, nil
}

func normalizeCreditDeduction(delta int) int {
	if delta == 0 {
		return 0
	}
	if delta > 0 {
		return -delta
	}
	return delta
}

func cleanStringList(items []string, maxCount int) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
		if maxCount > 0 && len(out) >= maxCount {
			break
		}
	}
	return out
}

func errorToMachineCode(err error) string {
	switch {
	case errors.Is(err, api.ErrNotFound):
		return "moderation.not_found"
	case errors.Is(err, api.ErrTargetNotFound):
		return "moderation.target_not_found"
	case errors.Is(err, api.ErrLeaseConflict):
		return "moderation.lease_conflict"
	case errors.Is(err, api.ErrInvalidState):
		return "moderation.invalid_state"
	case errors.Is(err, api.ErrInvalidInput):
		return "moderation.invalid_input"
	case errors.Is(err, api.ErrForbidden):
		return "moderation.forbidden"
	default:
		return "moderation.service_unavailable"
	}
}
