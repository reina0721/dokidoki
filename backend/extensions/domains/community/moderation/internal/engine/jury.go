package engine

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

var (
	reEmail       = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reMention     = regexp.MustCompile(`@[A-Za-z0-9_\-.]{1,64}`)
	reUIDToken    = regexp.MustCompile(`(?i)\b(?:uid|user_id|userid)[:=\s#]*[0-9]{1,20}\b`)
	reProfileURL  = regexp.MustCompile(`(?i)https?://[^\s]+/(?:user|users|space|u|member)/[^\s]+`)
	reProfilePath = regexp.MustCompile(`(?i)/(?:user|users|space|u|member)/[A-Za-z0-9_\-.]+`)
)

const (
	maxJuryBodyRunes   = 4000
	maxJuryReasonRunes = 128
)

// ScrubJuryText removes author identifiers, @handles, UIDs, emails, and user profile URLs
// from disputed comment/danmaku text before dispatching it to Discipline Jury members.
func ScrubJuryText(raw string, sensitiveIdentifiers ...string) string {
	out := strings.TrimSpace(raw)
	if out == "" {
		return ""
	}
	for _, ident := range sensitiveIdentifiers {
		v := strings.TrimSpace(ident)
		if len(v) >= 2 {
			out = replaceCaseInsensitive(out, v, "[redacted]")
		}
	}
	out = reProfileURL.ReplaceAllString(out, "[redacted-profile]")
	out = reEmail.ReplaceAllString(out, "[redacted-email]")
	out = reUIDToken.ReplaceAllString(out, "[redacted-uid]")
	out = reMention.ReplaceAllString(out, "@[redacted]")
	out = reProfilePath.ReplaceAllString(out, "/[redacted]")
	return out
}

func replaceCaseInsensitive(text, needle, replacement string) string {
	lowerText := strings.ToLower(text)
	lowerNeedle := strings.ToLower(needle)
	if lowerNeedle == "" || !strings.Contains(lowerText, lowerNeedle) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	pos := 0
	for {
		idx := strings.Index(lowerText[pos:], lowerNeedle)
		if idx < 0 {
			b.WriteString(text[pos:])
			break
		}
		b.WriteString(text[pos : pos+idx])
		b.WriteString(replacement)
		pos += idx + len(lowerNeedle)
	}
	return b.String()
}

// GetJuryStatus computes the user's Discipline Jury membership and current eligibility.
func (s *Service) GetJuryStatus(ctx context.Context, accountID string, uid int64, now int64) (api.JuryStatusSummary, error) {
	if s.store == nil {
		return api.JuryStatusSummary{}, api.ErrStorageUnavailable
	}
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return api.JuryStatusSummary{}, api.ErrInvalidInput
	}
	now = s.nowMillis(now)
	cfg := s.settings(ctx)

	scoreStatus, err := s.GetCreditScoreStatus(ctx, accountID, uid, now)
	if err != nil {
		return api.JuryStatusSummary{}, err
	}
	activePenalties, err := s.store.CountActivePenalties(ctx, accountID, now)
	if err != nil {
		return api.JuryStatusSummary{}, err
	}
	member, found, err := s.store.GetJuryMember(ctx, accountID)
	if err != nil {
		return api.JuryStatusSummary{}, err
	}
	var memberPtr *api.JuryMember
	if found {
		memberPtr = &member
	}

	eligible := true
	ineligibleReason := ""
	switch {
	case scoreStatus.Score < cfg.JuryMinCreditScore:
		eligible = false
		ineligibleReason = "credit_score_below_minimum"
	case scoreStatus.ActiveRestrictionsCount > 0:
		eligible = false
		ineligibleReason = "active_capability_restriction"
	case activePenalties > 0:
		eligible = false
		ineligibleReason = "active_penalty_notice"
	case memberPtr != nil && memberPtr.Status == api.JuryMemberSuspended:
		eligible = false
		ineligibleReason = "jury_membership_suspended"
	}

	return api.JuryStatusSummary{
		Member:             memberPtr,
		Eligible:           eligible,
		IneligibleReason:   ineligibleReason,
		CurrentCreditScore: scoreStatus.Score,
		MinCreditScore:     cfg.JuryMinCreditScore,
		ActivePenaltyCount: activePenalties + scoreStatus.ActiveRestrictionsCount,
	}, nil
}

// ApplyJury enrolls an eligible account into the Discipline Jury.
func (s *Service) ApplyJury(ctx context.Context, accountID string, uid int64, now int64) (api.JuryStatusSummary, error) {
	if s.store == nil {
		return api.JuryStatusSummary{}, api.ErrStorageUnavailable
	}
	now = s.nowMillis(now)
	status, err := s.GetJuryStatus(ctx, accountID, uid, now)
	if err != nil {
		return api.JuryStatusSummary{}, err
	}
	if !status.Eligible {
		return status, api.ErrJuryIneligible
	}
	saved, err := s.store.UpsertJuryMember(ctx, api.JuryMember{
		AccountID: strings.TrimSpace(accountID),
		UID:       uid,
		Status:    api.JuryMemberActive,
		JoinedAt:  now,
		UpdatedAt: now,
	})
	if err != nil {
		return api.JuryStatusSummary{}, err
	}
	status.Member = &saved
	return status, nil
}

// CreateJuryCase escalates a disputed comment/danmaku moderation case into an anonymized jury case.
func (s *Service) CreateJuryCase(ctx context.Context, in api.CreateJuryCaseInput) (api.JuryCase, error) {
	if s.store == nil {
		return api.JuryCase{}, api.ErrStorageUnavailable
	}
	now := s.nowMillis(in.Now)
	sourceCaseID := strings.TrimSpace(in.SourceCaseID)
	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	targetID := strings.TrimSpace(in.TargetID)
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	contextText := strings.TrimSpace(in.ContextText)
	reasonCategory := strings.ToLower(strings.TrimSpace(in.ReasonCategory))

	var subjectAccountID string
	var subjectUID int64
	var reporterIDs []string

	if sourceCaseID != "" {
		detail, err := s.store.GetCaseDetail(ctx, sourceCaseID)
		if err != nil {
			return api.JuryCase{}, err
		}
		if targetType == "" {
			targetType = detail.Case.TargetType
		}
		if targetID == "" {
			targetID = detail.Case.TargetID
		}
		if title == "" {
			title = detail.Case.Snapshot.Title
		}
		if body == "" {
			body = detail.Case.Snapshot.Body
		}
		subjectAccountID = detail.Case.SubjectAccountID
		if subjectAccountID == "" {
			subjectAccountID = detail.Case.Snapshot.AuthorAccountID
		}
		subjectUID = detail.Case.SubjectUID
		if subjectUID == 0 {
			subjectUID = detail.Case.Snapshot.AuthorUID
		}
		for _, rep := range detail.Reports {
			if rep.ReporterAccountID != "" {
				reporterIDs = append(reporterIDs, rep.ReporterAccountID)
			}
			if reasonCategory == "" && rep.ReasonCategory != "" {
				reasonCategory = rep.ReasonCategory
			}
		}
	}

	if targetType == "" || targetID == "" {
		return api.JuryCase{}, api.ErrInvalidInput
	}
	if reasonCategory == "" {
		reasonCategory = "other"
	}
	if !api.ValidReportReason(reasonCategory) {
		return api.JuryCase{}, api.ErrInvalidInput
	}
	if utf8.RuneCountInString(body) > maxJuryBodyRunes || utf8.RuneCountInString(contextText) > maxJuryBodyRunes {
		return api.JuryCase{}, api.ErrInvalidInput
	}

	// Collect all known author identifiers so they are unconditionally scrubbed from the jury payload.
	var sensitive []string
	if subjectAccountID != "" {
		sensitive = append(sensitive, subjectAccountID)
	}
	if subjectUID > 0 {
		sensitive = append(sensitive, strconv.FormatInt(subjectUID, 10))
	}

	jc := api.JuryCase{
		SourceCaseID:       sourceCaseID,
		TargetType:         targetType,
		TargetID:           targetID,
		SubjectAccountID:   subjectAccountID,
		ReporterAccountIDs: cleanStringList(reporterIDs, 0),
		ReasonCategory:     reasonCategory,
		ScrubbedTitle:      ScrubJuryText(title, sensitive...),
		ScrubbedBody:       ScrubJuryText(body, sensitive...),
		ScrubbedContext:    ScrubJuryText(contextText, sensitive...),
		Status:             api.JuryCaseOpen,
		CreatedBy:          strings.TrimSpace(in.ActorID),
		CreatedAt:          now,
	}

	saved, err := s.store.CreateJuryCase(ctx, jc)
	if err != nil {
		s.emitAudit(ctx, auditJuryCaseCreate, in.ActorID, targetAuditRef(targetType, targetID), audit.WriteFailure(err))
		return api.JuryCase{}, err
	}
	s.emitAudit(ctx, auditJuryCaseCreate, in.ActorID, audit.Ref("jury_case", saved.JuryCaseID), audit.Succeeded)
	return saved, nil
}

// NextJuryCase dispatches one randomized scrubbed open jury case to an active eligible juror,
// excluding self-authored content, self-reported cases, and cases already voted by this juror.
func (s *Service) NextJuryCase(ctx context.Context, jurorAccountID string, jurorUID int64, now int64) (*api.JuryCase, error) {
	if s.store == nil {
		return nil, api.ErrStorageUnavailable
	}
	now = s.nowMillis(now)
	status, err := s.GetJuryStatus(ctx, jurorAccountID, jurorUID, now)
	if err != nil {
		return nil, err
	}
	if !status.Eligible || status.Member == nil || status.Member.Status != api.JuryMemberActive {
		return nil, api.ErrJuryIneligible
	}

	candidates, err := s.store.ListOpenJuryCasesForJuror(ctx, strings.TrimSpace(jurorAccountID), 32)
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	chosen := candidates[s.randIntn(len(candidates))]
	return &chosen, nil
}

// VoteJuryCase records a juror's vote and settles the case once votes reach juryQuorum
// with a supermajority >= juryConsensusRatio, invoking ModerationTarget.Remove on violation consensus.
func (s *Service) VoteJuryCase(ctx context.Context, in api.CastJuryVoteInput) (api.CastJuryVoteOutcome, error) {
	if s.store == nil {
		return api.CastJuryVoteOutcome{}, api.ErrStorageUnavailable
	}
	juryCaseID := strings.TrimSpace(in.JuryCaseID)
	jurorID := strings.TrimSpace(in.JurorAccountID)
	verdict := strings.ToLower(strings.TrimSpace(in.Verdict))
	reasonTag := strings.TrimSpace(in.ReasonTag)

	if juryCaseID == "" || jurorID == "" || !api.ValidJuryVoteVerdict(verdict) || utf8.RuneCountInString(reasonTag) > maxJuryReasonRunes {
		return api.CastJuryVoteOutcome{}, api.ErrInvalidInput
	}

	now := s.nowMillis(in.Now)
	status, err := s.GetJuryStatus(ctx, jurorID, in.JurorUID, now)
	if err != nil {
		return api.CastJuryVoteOutcome{}, err
	}
	if !status.Eligible || status.Member == nil || status.Member.Status != api.JuryMemberActive {
		return api.CastJuryVoteOutcome{}, api.ErrJuryIneligible
	}

	existing, err := s.store.GetJuryCase(ctx, juryCaseID)
	if err != nil {
		return api.CastJuryVoteOutcome{}, err
	}
	if existing.Status != api.JuryCaseOpen {
		return api.CastJuryVoteOutcome{}, api.ErrInvalidState
	}
	if existing.SubjectAccountID != "" && existing.SubjectAccountID == jurorID {
		return api.CastJuryVoteOutcome{}, api.ErrJurySelfJudge
	}
	for _, repID := range existing.ReporterAccountIDs {
		if repID == jurorID {
			return api.CastJuryVoteOutcome{}, api.ErrJurySelfJudge
		}
	}

	vote, updatedCase, err := s.store.RecordJuryVote(ctx, api.JuryVote{
		JuryCaseID:     juryCaseID,
		JurorAccountID: jurorID,
		Verdict:        verdict,
		ReasonTag:      reasonTag,
		CreatedAt:      now,
	})
	if err != nil {
		return api.CastJuryVoteOutcome{}, err
	}

	cfg := s.settings(ctx)
	settled := false
	finalVerdict := ""
	if updatedCase.Status == api.JuryCaseOpen && updatedCase.TotalVotes >= cfg.JuryQuorum {
		decisive := updatedCase.ViolationVotes + updatedCase.NoViolationVotes
		if decisive > 0 {
			violationRatio := float64(updatedCase.ViolationVotes) / float64(decisive)
			noViolationRatio := float64(updatedCase.NoViolationVotes) / float64(decisive)
			switch {
			case violationRatio >= cfg.JuryConsensusRatio:
				finalVerdict = api.JuryVerdictViolation
			case noViolationRatio >= cfg.JuryConsensusRatio:
				finalVerdict = api.JuryVerdictNoViolation
			case updatedCase.TotalVotes >= cfg.JuryQuorum*2:
				finalVerdict = api.JuryVerdictInconclusive
			}
		} else if updatedCase.TotalVotes >= cfg.JuryQuorum*2 {
			finalVerdict = api.JuryVerdictInconclusive
		}
	}

	if finalVerdict != "" {
		settledCase, won, settleErr := s.store.TrySettleJuryCase(ctx, juryCaseID, finalVerdict, now)
		if settleErr != nil {
			return api.CastJuryVoteOutcome{}, settleErr
		}
		if won {
			updatedCase = settledCase
			settled = true
			s.finalizeJurySettlement(ctx, settledCase, finalVerdict, now)
		}
	}

	return api.CastJuryVoteOutcome{
		Vote:    vote,
		Case:    updatedCase,
		Settled: settled,
	}, nil
}

func (s *Service) finalizeJurySettlement(ctx context.Context, jc api.JuryCase, finalVerdict string, now int64) {
	actorTag := "jury:" + jc.JuryCaseID
	_ = s.store.RecordJurorConsensusOutcome(ctx, jc.JuryCaseID, finalVerdict, now)

	switch finalVerdict {
	case api.JuryVerdictViolation:
		if handler, ok := s.targets.Get(jc.TargetType); ok && handler.Remove != nil {
			if err := handler.Remove(ctx, jc.TargetID, actorTag, "jury_consensus_violation"); err != nil && s.logger != nil {
				s.logger.Warn("moderation jury target removal failed", "juryCaseId", jc.JuryCaseID, "targetType", jc.TargetType, "targetId", jc.TargetID, "error", err)
			}
		}
		if jc.SourceCaseID != "" {
			_, _, _ = s.store.ResolveCaseRecord(ctx, jc.SourceCaseID, actorTag, api.DecisionRemoveContent, "jury_consensus_violation", "community_jury", now)
		}
		_, _ = s.store.RecordAction(ctx, api.ModerationAction{
			CaseID:           jc.SourceCaseID,
			TargetType:       jc.TargetType,
			TargetID:         jc.TargetID,
			SubjectAccountID: jc.SubjectAccountID,
			ActorAccountID:   actorTag,
			Decision:         api.DecisionRemoveContent,
			Reason:           "jury_consensus_violation",
			ViolationClause:  "community_jury",
			CreatedAt:        now,
		})
		if jc.SubjectAccountID != "" {
			s.sendSystemNotice(
				ctx,
				jc.SubjectAccountID,
				"penalty",
				"",
				0,
				jc.TargetType,
				jc.TargetID,
				"Community Discipline Jury ruling",
				"jury_consensus_violation",
				"/me/penalties",
			)
		}
	case api.JuryVerdictNoViolation:
		if jc.SourceCaseID != "" {
			_, _, _ = s.store.ResolveCaseRecord(ctx, jc.SourceCaseID, actorTag, api.DecisionDismiss, "jury_consensus_no_violation", "", now)
		}
		_, _ = s.store.RecordAction(ctx, api.ModerationAction{
			CaseID:           jc.SourceCaseID,
			TargetType:       jc.TargetType,
			TargetID:         jc.TargetID,
			SubjectAccountID: jc.SubjectAccountID,
			ActorAccountID:   actorTag,
			Decision:         api.DecisionDismiss,
			Reason:           "jury_consensus_no_violation",
			CreatedAt:        now,
		})
	}

	s.emitAudit(ctx, auditJuryCaseSettle, "", audit.Ref("jury_case", jc.JuryCaseID), audit.Succeeded)
}
