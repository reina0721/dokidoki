package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/moderation/api"
)

// --- 1. Sensitive Words DTOs ---

type CreateSensitiveWordRequest struct {
	Word        string                       `json:"word"`
	Tier        string                       `json:"tier"`
	Category    string                       `json:"category"`
	Replacement string                       `json:"replacement"`
	Enabled     *bool                        `json:"enabled"`
	Items       []CreateSensitiveWordRequest `json:"items"`
}

type ImportSensitiveWordsRequest struct {
	Items []CreateSensitiveWordRequest `json:"items"`
}

type UpdateSensitiveWordRequest struct {
	Word        *string `json:"word"`
	Tier        *string `json:"tier"`
	Category    *string `json:"category"`
	Replacement *string `json:"replacement"`
	Enabled     *bool   `json:"enabled"`
}

type TestSensitiveWordsRequest struct {
	Text string `json:"text"`
}

type SensitiveWordDTO struct {
	WordID      string `json:"wordId"`
	Word        string `json:"word"`
	Tier        string `json:"tier"`
	Category    string `json:"category"`
	Replacement string `json:"replacement"`
	Enabled     bool   `json:"enabled"`
	CreatedBy   string `json:"createdBy"`
	UpdatedBy   string `json:"updatedBy"`
	CreatedAt   int64  `json:"createdAt"`
	UpdatedAt   int64  `json:"updatedAt"`
}

type ImportSensitiveWordsDTO struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
}

type SensitiveWordDryRunDTO struct {
	Original      string   `json:"original"`
	Normalized    string   `json:"normalized"`
	EffectiveTier string   `json:"effectiveTier"`
	Sanitized     string   `json:"sanitized"`
	MatchedWords  []string `json:"matchedWords"`
	Categories    []string `json:"categories"`
}

func toSensitiveWordDTO(w api.SensitiveWord) SensitiveWordDTO {
	return SensitiveWordDTO{
		WordID:      w.WordID,
		Word:        w.Word,
		Tier:        w.Tier,
		Category:    w.Category,
		Replacement: w.Replacement,
		Enabled:     w.Enabled,
		CreatedBy:   w.CreatedBy,
		UpdatedBy:   w.UpdatedBy,
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
}

// --- 2 & 3. Cases, Reports, Actions & QA Sampling DTOs ---

type SubmitReportRequest struct {
	TargetType     string   `json:"targetType"`
	TargetID       string   `json:"targetId"`
	ReasonCategory string   `json:"reasonCategory"`
	Description    string   `json:"description"`
	EvidenceKeys   []string `json:"evidenceKeys"`
}

type SnapshotDTO struct {
	TargetType      string   `json:"targetType"`
	TargetID        string   `json:"targetId"`
	AuthorAccountID string   `json:"authorAccountId,omitempty"`
	AuthorUID       int64    `json:"authorUid,omitempty"`
	Title           string   `json:"title,omitempty"`
	Body            string   `json:"body,omitempty"`
	MediaKeys       []string `json:"mediaKeys"`
	Status          string   `json:"status,omitempty"`
	CreatedAt       int64    `json:"createdAt,omitempty"`
}

func toSnapshotDTO(s content.ModerationSnapshot) SnapshotDTO {
	keys := s.MediaKeys
	if keys == nil {
		keys = []string{}
	}
	return SnapshotDTO{
		TargetType:      s.TargetType,
		TargetID:        s.TargetID,
		AuthorAccountID: s.AuthorAccountID,
		AuthorUID:       s.AuthorUID,
		Title:           s.Title,
		Body:            s.Body,
		MediaKeys:       keys,
		Status:          s.Status,
		CreatedAt:       s.CreatedAt,
	}
}

type ModerationCaseDTO struct {
	CaseID           string           `json:"caseId"`
	TargetType       string           `json:"targetType"`
	TargetID         string           `json:"targetId"`
	SubjectAccountID string           `json:"subjectAccountId,omitempty"`
	SubjectUID       int64            `json:"subjectUid,omitempty"`
	Status           string           `json:"status"`
	PriorityScore    int              `json:"priorityScore"`
	Escalated        bool             `json:"escalated"`
	EscalatedAt      int64            `json:"escalatedAt,omitempty"`
	ReportCount      int64            `json:"reportCount"`
	ReasonCounts     map[string]int64 `json:"reasonCounts"`
	Snapshot         SnapshotDTO      `json:"snapshot"`
	LeasedBy         string           `json:"leasedBy,omitempty"`
	LeasedAt         int64            `json:"leasedAt,omitempty"`
	LeaseExpiresAt   int64            `json:"leaseExpiresAt,omitempty"`
	Decision         string           `json:"decision,omitempty"`
	ResolutionNote   string           `json:"resolutionNote,omitempty"`
	ViolationClause  string           `json:"violationClause,omitempty"`
	ResolvedBy       string           `json:"resolvedBy,omitempty"`
	ResolvedAt       int64            `json:"resolvedAt,omitempty"`
	CreatedAt        int64            `json:"createdAt"`
	UpdatedAt        int64            `json:"updatedAt"`
}

func toCaseDTO(c api.ModerationCase) ModerationCaseDTO {
	rc := c.ReasonCounts
	if rc == nil {
		rc = map[string]int64{}
	}
	return ModerationCaseDTO{
		CaseID:           c.CaseID,
		TargetType:       c.TargetType,
		TargetID:         c.TargetID,
		SubjectAccountID: c.SubjectAccountID,
		SubjectUID:       c.SubjectUID,
		Status:           c.Status,
		PriorityScore:    c.PriorityScore,
		Escalated:        c.Escalated,
		EscalatedAt:      c.EscalatedAt,
		ReportCount:      c.ReportCount,
		ReasonCounts:     rc,
		Snapshot:         toSnapshotDTO(c.Snapshot),
		LeasedBy:         c.LeasedBy,
		LeasedAt:         c.LeasedAt,
		LeaseExpiresAt:   c.LeaseExpiresAt,
		Decision:         c.Decision,
		ResolutionNote:   c.ResolutionNote,
		ViolationClause:  c.ViolationClause,
		ResolvedBy:       c.ResolvedBy,
		ResolvedAt:       c.ResolvedAt,
		CreatedAt:        c.CreatedAt,
		UpdatedAt:        c.UpdatedAt,
	}
}

type UserReportDTO struct {
	ReportID          string   `json:"reportId"`
	CaseID            string   `json:"caseId"`
	ReporterAccountID string   `json:"reporterAccountId,omitempty"`
	ReporterUID       int64    `json:"reporterUid,omitempty"`
	TargetType        string   `json:"targetType"`
	TargetID          string   `json:"targetId"`
	ReasonCategory    string   `json:"reasonCategory"`
	Description       string   `json:"description"`
	EvidenceKeys      []string `json:"evidenceKeys"`
	CreatedAt         int64    `json:"createdAt"`
}

func toUserReportDTO(r api.UserReport) UserReportDTO {
	keys := r.EvidenceKeys
	if keys == nil {
		keys = []string{}
	}
	return UserReportDTO{
		ReportID:          r.ReportID,
		CaseID:            r.CaseID,
		ReporterAccountID: r.ReporterAccountID,
		ReporterUID:       r.ReporterUID,
		TargetType:        r.TargetType,
		TargetID:          r.TargetID,
		ReasonCategory:    r.ReasonCategory,
		Description:       r.Description,
		EvidenceKeys:      keys,
		CreatedAt:         r.CreatedAt,
	}
}

type SubmitReportDTO struct {
	Report    UserReportDTO `json:"report"`
	CaseID    string        `json:"caseId"`
	Status    string        `json:"status"`
	Escalated bool          `json:"escalated"`
}

type MyReportDTO struct {
	Report         UserReportDTO `json:"report"`
	CaseStatus     string        `json:"caseStatus"`
	CaseDecision   string        `json:"caseDecision,omitempty"`
	ResolutionNote string        `json:"resolutionNote,omitempty"`
	ResolvedAt     int64         `json:"resolvedAt,omitempty"`
}

type ModerationActionDTO struct {
	ActionID         string `json:"actionId"`
	CaseID           string `json:"caseId"`
	TargetType       string `json:"targetType"`
	TargetID         string `json:"targetId"`
	SubjectAccountID string `json:"subjectAccountId,omitempty"`
	ActorAccountID   string `json:"actorAccountId"`
	Decision         string `json:"decision"`
	Reason           string `json:"reason"`
	ViolationClause  string `json:"violationClause,omitempty"`
	Capability       string `json:"capability,omitempty"`
	DurationSeconds  int64  `json:"durationSeconds,omitempty"`
	CreditDelta      int    `json:"creditDelta,omitempty"`
	CreatedAt        int64  `json:"createdAt"`
}

func toActionDTO(a api.ModerationAction) ModerationActionDTO {
	return ModerationActionDTO{
		ActionID:         a.ActionID,
		CaseID:           a.CaseID,
		TargetType:       a.TargetType,
		TargetID:         a.TargetID,
		SubjectAccountID: a.SubjectAccountID,
		ActorAccountID:   a.ActorAccountID,
		Decision:         a.Decision,
		Reason:           a.Reason,
		ViolationClause:  a.ViolationClause,
		Capability:       a.Capability,
		DurationSeconds:  a.DurationSeconds,
		CreditDelta:      a.CreditDelta,
		CreatedAt:        a.CreatedAt,
	}
}

type CaseDetailDTO struct {
	Case    ModerationCaseDTO     `json:"case"`
	Reports []UserReportDTO       `json:"reports"`
	Actions []ModerationActionDTO `json:"actions"`
}

type ResolveCaseRequest struct {
	Decision        string `json:"decision"`
	Reason          string `json:"reason"`
	ViolationClause string `json:"violationClause"`
	Capability      string `json:"capability"`
	DurationSeconds int64  `json:"durationSeconds"`
	CreditDelta     int    `json:"creditDelta"`
}

type BatchResolveCasesRequest struct {
	CaseIDs         []string `json:"caseIds"`
	Decision        string   `json:"decision"`
	Reason          string   `json:"reason"`
	ViolationClause string   `json:"violationClause"`
	Capability      string   `json:"capability"`
	DurationSeconds int64    `json:"durationSeconds"`
	CreditDelta     int      `json:"creditDelta"`
}

type BatchResolveFailureDTO struct {
	CaseID string `json:"caseId"`
	Code   string `json:"code"`
}

type BatchResolveDTO struct {
	Succeeded []ModerationCaseDTO      `json:"succeeded"`
	Failed    []BatchResolveFailureDTO `json:"failed"`
}

type DrawQASamplesRequest struct {
	ReviewerAccountID string   `json:"reviewerAccountId"`
	Rate              *float64 `json:"rate"`
	Limit             int      `json:"limit"`
}

type ReviewQASampleRequest struct {
	Verdict string `json:"verdict"`
	Note    string `json:"note"`
}

type QASampleDTO struct {
	SampleID         string `json:"sampleId"`
	CaseID           string `json:"caseId"`
	OriginalReviewer string `json:"originalReviewer"`
	OriginalDecision string `json:"originalDecision"`
	TargetType       string `json:"targetType"`
	TargetID         string `json:"targetId"`
	Status           string `json:"status"`
	Verdict          string `json:"verdict,omitempty"`
	QAReviewerID     string `json:"qaReviewerId,omitempty"`
	Note             string `json:"note,omitempty"`
	DrawnAt          int64  `json:"drawnAt"`
	ReviewedAt       int64  `json:"reviewedAt,omitempty"`
}

func toQASampleDTO(s api.QASample) QASampleDTO {
	return QASampleDTO{
		SampleID:         s.SampleID,
		CaseID:           s.CaseID,
		OriginalReviewer: s.OriginalReviewer,
		OriginalDecision: s.OriginalDecision,
		TargetType:       s.TargetType,
		TargetID:         s.TargetID,
		Status:           s.Status,
		Verdict:          s.Verdict,
		QAReviewerID:     s.QAReviewerID,
		Note:             s.Note,
		DrawnAt:          s.DrawnAt,
		ReviewedAt:       s.ReviewedAt,
	}
}

type ReviewerQAStatsDTO struct {
	ReviewerAccountID string  `json:"reviewerAccountId,omitempty"`
	TotalSamples      int64   `json:"totalSamples"`
	ReviewedCount     int64   `json:"reviewedCount"`
	AccurateCount     int64   `json:"accurateCount"`
	OverturnedCount   int64   `json:"overturnedCount"`
	AccuracyRate      float64 `json:"accuracyRate"`
}

func toQAStatsDTO(st api.ReviewerQAStats) ReviewerQAStatsDTO {
	return ReviewerQAStatsDTO{
		ReviewerAccountID: st.ReviewerAccountID,
		TotalSamples:      st.TotalSamples,
		ReviewedCount:     st.ReviewedCount,
		AccurateCount:     st.AccurateCount,
		OverturnedCount:   st.OverturnedCount,
		AccuracyRate:      st.AccuracyRate,
	}
}

type QASamplesListDTO struct {
	Items []QASampleDTO      `json:"items"`
	Stats ReviewerQAStatsDTO `json:"stats"`
}

type ReviewQASampleDTO struct {
	Sample QASampleDTO        `json:"sample"`
	Stats  ReviewerQAStatsDTO `json:"stats"`
}

// --- 4. Capability Restrictions DTOs ---

type SetCapabilityRestrictionRequest struct {
	AccountID       string `json:"accountId"`
	Capability      string `json:"capability"`
	Reason          string `json:"reason"`
	ViolationClause string `json:"violationClause"`
	DurationSeconds int64  `json:"durationSeconds"`
	CreditDelta     int    `json:"creditDelta"`
}

type CapabilityRestrictionDTO struct {
	RestrictionID   string `json:"restrictionId"`
	AccountID       string `json:"accountId,omitempty"`
	UID             int64  `json:"uid,omitempty"`
	Capability      string `json:"capability"`
	Reason          string `json:"reason"`
	ViolationClause string `json:"violationClause,omitempty"`
	IssuedBy        string `json:"issuedBy,omitempty"`
	IssuedAt        int64  `json:"issuedAt"`
	ExpiresAt       *int64 `json:"expiresAt,omitempty"`
	RevokedAt       *int64 `json:"revokedAt,omitempty"`
	Permanent       bool   `json:"permanent"`
}

func toCapabilityRestrictionDTO(r api.CapabilityRestriction, includeAdmin bool) CapabilityRestrictionDTO {
	dto := CapabilityRestrictionDTO{
		RestrictionID:   r.RestrictionID,
		Capability:      r.Capability,
		Reason:          r.Reason,
		ViolationClause: r.ViolationClause,
		IssuedAt:        r.IssuedAt,
		ExpiresAt:       r.ExpiresAt,
		RevokedAt:       r.RevokedAt,
		Permanent:       r.ExpiresAt == nil || *r.ExpiresAt <= 0,
	}
	if includeAdmin {
		dto.AccountID = r.AccountID
		dto.UID = r.UID
		dto.IssuedBy = r.IssuedBy
	}
	return dto
}

type SetCapabilityRestrictionDTO struct {
	Restriction CapabilityRestrictionDTO `json:"restriction"`
	Penalty     *PenaltyNoticeDTO        `json:"penalty,omitempty"`
}

// --- 5. Credit Score, Penalties, Appeals & Transparency DTOs ---

type CreditScoreStatusDTO struct {
	Score                   int    `json:"score"`
	MinScore                int    `json:"minScore"`
	MaxScore                int    `json:"maxScore"`
	Standing                string `json:"standing"`
	ActiveRestrictionsCount int    `json:"activeRestrictionsCount"`
	LastPenaltyAt           int64  `json:"lastPenaltyAt,omitempty"`
	LastRecoveryAt          int64  `json:"lastRecoveryAt,omitempty"`
	NextRecoveryAt          int64  `json:"nextRecoveryAt,omitempty"`
	UpdatedAt               int64  `json:"updatedAt,omitempty"`
}

type CreditLedgerEntryDTO struct {
	LedgerID       string `json:"ledgerId"`
	Delta          int    `json:"delta"`
	BalanceAfter   int    `json:"balanceAfter"`
	Reason         string `json:"reason"`
	RefType        string `json:"refType"`
	RefID          string `json:"refId,omitempty"`
	ActorAccountID string `json:"actorAccountId,omitempty"`
	CreatedAt      int64  `json:"createdAt"`
}

func toCreditLedgerDTO(e api.CreditLedgerEntry) CreditLedgerEntryDTO {
	return CreditLedgerEntryDTO{
		LedgerID:       e.LedgerID,
		Delta:          e.Delta,
		BalanceAfter:   e.BalanceAfter,
		Reason:         e.Reason,
		RefType:        e.RefType,
		RefID:          e.RefID,
		ActorAccountID: e.ActorAccountID,
		CreatedAt:      e.CreatedAt,
	}
}

type AdjustCreditScoreRequest struct {
	AccountID          string `json:"accountId"`
	Delta              int    `json:"delta"`
	Reason             string `json:"reason"`
	ViolationClause    string `json:"violationClause"`
	IssuePenaltyNotice *bool  `json:"issuePenaltyNotice"`
}

type AdjustCreditScoreDTO struct {
	AccountID string               `json:"accountId"`
	UID       int64                `json:"uid"`
	Score     int                  `json:"score"`
	Ledger    CreditLedgerEntryDTO `json:"ledger"`
	Penalty   *PenaltyNoticeDTO    `json:"penalty,omitempty"`
}

type PenaltyNoticeDTO struct {
	PenaltyID            string `json:"penaltyId"`
	CaseID               string `json:"caseId,omitempty"`
	TargetType           string `json:"targetType,omitempty"`
	TargetID             string `json:"targetId,omitempty"`
	ViolationClause      string `json:"violationClause,omitempty"`
	Reason               string `json:"reason"`
	Capability           string `json:"capability,omitempty"`
	RestrictionExpiresAt *int64 `json:"restrictionExpiresAt,omitempty"`
	CreditDelta          int    `json:"creditDelta,omitempty"`
	AppealDeadline       int64  `json:"appealDeadline"`
	Status               string `json:"status"`
	CreatedAt            int64  `json:"createdAt"`
}

func toPenaltyNoticeDTO(p api.PenaltyNotice) PenaltyNoticeDTO {
	return PenaltyNoticeDTO{
		PenaltyID:            p.PenaltyID,
		CaseID:               p.CaseID,
		TargetType:           p.TargetType,
		TargetID:             p.TargetID,
		ViolationClause:      p.ViolationClause,
		Reason:               p.Reason,
		Capability:           p.Capability,
		RestrictionExpiresAt: p.RestrictionExpiresAt,
		CreditDelta:          p.CreditDelta,
		AppealDeadline:       p.AppealDeadline,
		Status:               p.Status,
		CreatedAt:            p.CreatedAt,
	}
}

type SubmitAppealRequest struct {
	PenaltyID         string   `json:"penaltyId"`
	Statement         string   `json:"statement"`
	EvidenceAssetKeys []string `json:"evidenceAssetKeys"`
}

type ResolveAppealRequest struct {
	Decision       string `json:"decision"`
	ResolutionNote string `json:"resolutionNote"`
}

type AppealDTO struct {
	AppealID          string            `json:"appealId"`
	PenaltyID         string            `json:"penaltyId"`
	CaseID            string            `json:"caseId,omitempty"`
	AccountID         string            `json:"accountId,omitempty"`
	UID               int64             `json:"uid,omitempty"`
	Statement         string            `json:"statement"`
	EvidenceAssetKeys []string          `json:"evidenceAssetKeys"`
	Status            string            `json:"status"`
	ReviewerID        string            `json:"reviewerId,omitempty"`
	ResolutionNote    string            `json:"resolutionNote,omitempty"`
	Penalty           *PenaltyNoticeDTO `json:"penalty,omitempty"`
	CaseSnapshot      *SnapshotDTO      `json:"caseSnapshot,omitempty"`
	CreatedAt         int64             `json:"createdAt"`
	ReviewedAt        int64             `json:"reviewedAt,omitempty"`
}

func toAppealDTO(a api.ModerationAppeal, includeAdmin bool) AppealDTO {
	keys := a.EvidenceAssetKeys
	if keys == nil {
		keys = []string{}
	}
	dto := AppealDTO{
		AppealID:          a.AppealID,
		PenaltyID:         a.PenaltyID,
		Statement:         a.Statement,
		EvidenceAssetKeys: keys,
		Status:            a.Status,
		ResolutionNote:    a.ResolutionNote,
		CreatedAt:         a.CreatedAt,
		ReviewedAt:        a.ReviewedAt,
	}
	if includeAdmin {
		dto.AccountID = a.AccountID
		dto.UID = a.UID
		dto.ReviewerID = a.ReviewerID
	}
	return dto
}

// TransparencyReportDTO carries strictly non-PII public monthly governance metrics.
type TransparencyReportDTO struct {
	Month                              string           `json:"month"`
	TotalReports                       int64            `json:"totalReports"`
	ResolvedCases                      int64            `json:"resolvedCases"`
	DismissedCases                     int64            `json:"dismissedCases"`
	ResolvedByCategory                 map[string]int64 `json:"resolvedByCategory"`
	ResolvedByDecision                 map[string]int64 `json:"resolvedByDecision"`
	CapabilityRestrictionsIssued       int64            `json:"capabilityRestrictionsIssued"`
	CapabilityRestrictionsByCapability map[string]int64 `json:"capabilityRestrictionsByCapability"`
	JuryCasesSettled                   int64            `json:"juryCasesSettled"`
	JuryViolationCount                 int64            `json:"juryViolationCount"`
	JuryNoViolationCount               int64            `json:"juryNoViolationCount"`
	AppealsReviewed                    int64            `json:"appealsReviewed"`
	AppealsApproved                    int64            `json:"appealsApproved"`
	AppealOverturnRate                 float64          `json:"appealOverturnRate"`
	CommunityNotesPublished            int64            `json:"communityNotesPublished"`
}

func toTransparencyDTO(r api.MonthlyTransparencyReport) TransparencyReportDTO {
	return TransparencyReportDTO{
		Month:                              r.Month,
		TotalReports:                       r.TotalReports,
		ResolvedCases:                      r.ResolvedCases,
		DismissedCases:                     r.DismissedCases,
		ResolvedByCategory:                 r.ResolvedByCategory,
		ResolvedByDecision:                 r.ResolvedByDecision,
		CapabilityRestrictionsIssued:       r.CapabilityRestrictionsIssued,
		CapabilityRestrictionsByCapability: r.CapabilityRestrictionsByCapability,
		JuryCasesSettled:                   r.JuryCasesSettled,
		JuryViolationCount:                 r.JuryViolationCount,
		JuryNoViolationCount:               r.JuryNoViolationCount,
		AppealsReviewed:                    r.AppealsReviewed,
		AppealsApproved:                    r.AppealsApproved,
		AppealOverturnRate:                 r.AppealOverturnRate,
		CommunityNotesPublished:            r.CommunityNotesPublished,
	}
}

// --- 6. Discipline Jury DTOs ---

type JuryMemberDTO struct {
	Status         string  `json:"status"`
	TotalVotes     int64   `json:"totalVotes"`
	ConsensusVotes int64   `json:"consensusVotes"`
	ConsensusRate  float64 `json:"consensusRate"`
	JoinedAt       int64   `json:"joinedAt"`
}

type JuryStatusDTO struct {
	Member             *JuryMemberDTO `json:"member,omitempty"`
	Eligible           bool           `json:"eligible"`
	IneligibleReason   string         `json:"ineligibleReason,omitempty"`
	CurrentCreditScore int            `json:"currentCreditScore"`
	MinCreditScore     int            `json:"minCreditScore"`
	ActivePenaltyCount int            `json:"activePenaltyCount"`
}

func toJuryStatusDTO(s api.JuryStatusSummary) JuryStatusDTO {
	var m *JuryMemberDTO
	if s.Member != nil {
		rate := 0.0
		if s.Member.TotalVotes > 0 {
			rate = float64(s.Member.ConsensusVotes) / float64(s.Member.TotalVotes)
		}
		m = &JuryMemberDTO{
			Status:         s.Member.Status,
			TotalVotes:     s.Member.TotalVotes,
			ConsensusVotes: s.Member.ConsensusVotes,
			ConsensusRate:  rate,
			JoinedAt:       s.Member.JoinedAt,
		}
	}
	return JuryStatusDTO{
		Member:             m,
		Eligible:           s.Eligible,
		IneligibleReason:   s.IneligibleReason,
		CurrentCreditScore: s.CurrentCreditScore,
		MinCreditScore:     s.MinCreditScore,
		ActivePenaltyCount: s.ActivePenaltyCount,
	}
}

type CreateJuryCaseRequest struct {
	CaseID         string `json:"caseId"`
	TargetType     string `json:"targetType"`
	TargetID       string `json:"targetId"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	ContextText    string `json:"contextText"`
	ReasonCategory string `json:"reasonCategory"`
}

// JuryCasePublicDTO exposes ONLY anonymized scrubbed content to jurors (zero author identifiers).
type JuryCasePublicDTO struct {
	JuryCaseID       string `json:"juryCaseId"`
	TargetType       string `json:"targetType"`
	ReasonCategory   string `json:"reasonCategory"`
	ScrubbedTitle    string `json:"scrubbedTitle,omitempty"`
	ScrubbedBody     string `json:"scrubbedBody"`
	ScrubbedContext  string `json:"scrubbedContext,omitempty"`
	Status           string `json:"status"`
	FinalVerdict     string `json:"finalVerdict,omitempty"`
	ViolationVotes   int    `json:"violationVotes"`
	NoViolationVotes int    `json:"noViolationVotes"`
	AbstainVotes     int    `json:"abstainVotes"`
	TotalVotes       int    `json:"totalVotes"`
	CreatedAt        int64  `json:"createdAt"`
	SettledAt        int64  `json:"settledAt,omitempty"`
}

func toJuryCasePublicDTO(jc api.JuryCase) JuryCasePublicDTO {
	return JuryCasePublicDTO{
		JuryCaseID:       jc.JuryCaseID,
		TargetType:       jc.TargetType,
		ReasonCategory:   jc.ReasonCategory,
		ScrubbedTitle:    jc.ScrubbedTitle,
		ScrubbedBody:     jc.ScrubbedBody,
		ScrubbedContext:  jc.ScrubbedContext,
		Status:           jc.Status,
		FinalVerdict:     jc.FinalVerdict,
		ViolationVotes:   jc.ViolationVotes,
		NoViolationVotes: jc.NoViolationVotes,
		AbstainVotes:     jc.AbstainVotes,
		TotalVotes:       jc.TotalVotes,
		CreatedAt:        jc.CreatedAt,
		SettledAt:        jc.SettledAt,
	}
}

type CastJuryVoteRequest struct {
	Verdict   string `json:"verdict"`
	ReasonTag string `json:"reasonTag"`
}

type CastJuryVoteDTO struct {
	VoteID  string            `json:"voteId"`
	Verdict string            `json:"verdict"`
	Settled bool              `json:"settled"`
	Case    JuryCasePublicDTO `json:"case"`
}

// --- 7. Community Notes DTOs ---

type CreateCommunityNoteRequest struct {
	TargetType     string   `json:"targetType"`
	TargetRef      string   `json:"targetRef"`
	Summary        string   `json:"summary"`
	Classification string   `json:"classification"`
	Sources        []string `json:"sources"`
}

type RateCommunityNoteRequest struct {
	Helpfulness string   `json:"helpfulness"`
	Tags        []string `json:"tags"`
}

type CommunityNoteDTO struct {
	NoteID             string   `json:"noteId"`
	TargetType         string   `json:"targetType"`
	TargetRef          string   `json:"targetRef"`
	Summary            string   `json:"summary"`
	Classification     string   `json:"classification"`
	Sources            []string `json:"sources"`
	Status             string   `json:"status"`
	TotalRaters        int      `json:"totalRaters"`
	HelpfulCount       int      `json:"helpfulCount"`
	SomewhatCount      int      `json:"somewhatCount"`
	NotHelpfulCount    int      `json:"notHelpfulCount"`
	TotalHelpfulRatio  float64  `json:"totalHelpfulRatio"`
	GroupACount        int      `json:"groupACount"`
	GroupAHelpfulRatio float64  `json:"groupAHelpfulRatio"`
	GroupBCount        int      `json:"groupBCount"`
	GroupBHelpfulRatio float64  `json:"groupBHelpfulRatio"`
	PublishedAt        int64    `json:"publishedAt,omitempty"`
	CreatedAt          int64    `json:"createdAt"`
	UpdatedAt          int64    `json:"updatedAt"`
}

func toCommunityNoteDTO(n api.CommunityNote) CommunityNoteDTO {
	sources := n.Sources
	if sources == nil {
		sources = []string{}
	}
	return CommunityNoteDTO{
		NoteID:             n.NoteID,
		TargetType:         n.TargetType,
		TargetRef:          n.TargetRef,
		Summary:            n.Summary,
		Classification:     n.Classification,
		Sources:            sources,
		Status:             n.Status,
		TotalRaters:        n.TotalRaters,
		HelpfulCount:       n.HelpfulCount,
		SomewhatCount:      n.SomewhatCount,
		NotHelpfulCount:    n.NotHelpfulCount,
		TotalHelpfulRatio:  n.TotalHelpfulRatio,
		GroupACount:        n.GroupACount,
		GroupAHelpfulRatio: n.GroupAHelpfulRatio,
		GroupBCount:        n.GroupBCount,
		GroupBHelpfulRatio: n.GroupBHelpfulRatio,
		PublishedAt:        n.PublishedAt,
		CreatedAt:          n.CreatedAt,
		UpdatedAt:          n.UpdatedAt,
	}
}

type RateCommunityNoteDTO struct {
	RatingID    string           `json:"ratingId"`
	Helpfulness string           `json:"helpfulness"`
	Note        CommunityNoteDTO `json:"note"`
}

// --- Admin Extended DTOs ---

type ReopenCaseRequest struct {
	Reason string `json:"reason,omitempty"`
}

type UserGovernanceDTO struct {
	AccountID    string                     `json:"accountId"`
	UID          int64                      `json:"uid"`
	CreditScore  CreditScoreStatusDTO       `json:"creditScore"`
	CreditLedger []CreditLedgerEntryDTO     `json:"creditLedger"`
	Penalties    []PenaltyNoticeDTO         `json:"penalties"`
	Restrictions []CapabilityRestrictionDTO `json:"restrictions"`
}

type JuryCaseAdminDTO struct {
	JuryCaseID       string `json:"juryCaseId"`
	SourceCaseID     string `json:"sourceCaseId,omitempty"`
	TargetType       string `json:"targetType"`
	TargetID         string `json:"targetId"`
	SubjectAccountID string `json:"subjectAccountId,omitempty"`
	ReasonCategory   string `json:"reasonCategory"`
	ScrubbedTitle    string `json:"scrubbedTitle,omitempty"`
	ScrubbedBody     string `json:"scrubbedBody"`
	ScrubbedContext  string `json:"scrubbedContext,omitempty"`
	Status           string `json:"status"`
	FinalVerdict     string `json:"finalVerdict,omitempty"`
	ViolationVotes   int    `json:"violationVotes"`
	NoViolationVotes int    `json:"noViolationVotes"`
	AbstainVotes     int    `json:"abstainVotes"`
	TotalVotes       int    `json:"totalVotes"`
	CreatedBy        string `json:"createdBy,omitempty"`
	CreatedAt        int64  `json:"createdAt"`
	SettledAt        int64  `json:"settledAt,omitempty"`
}

func toJuryCaseAdminDTO(jc api.JuryCase) JuryCaseAdminDTO {
	return JuryCaseAdminDTO{
		JuryCaseID:       jc.JuryCaseID,
		SourceCaseID:     jc.SourceCaseID,
		TargetType:       jc.TargetType,
		TargetID:         jc.TargetID,
		SubjectAccountID: jc.SubjectAccountID,
		ReasonCategory:   jc.ReasonCategory,
		ScrubbedTitle:    jc.ScrubbedTitle,
		ScrubbedBody:     jc.ScrubbedBody,
		ScrubbedContext:  jc.ScrubbedContext,
		Status:           jc.Status,
		FinalVerdict:     jc.FinalVerdict,
		ViolationVotes:   jc.ViolationVotes,
		NoViolationVotes: jc.NoViolationVotes,
		AbstainVotes:     jc.AbstainVotes,
		TotalVotes:       jc.TotalVotes,
		CreatedBy:        jc.CreatedBy,
		CreatedAt:        jc.CreatedAt,
		SettledAt:        jc.SettledAt,
	}
}

type OverrideJuryCaseRequest struct {
	Verdict string `json:"verdict"`
	Note    string `json:"note,omitempty"`
}

type OverrideCommunityNoteRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}
