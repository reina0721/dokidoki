// Package api defines the public domain types, sentinel errors, validation
// helpers, persistence contract, engine interface, and narrow cross-leaf
// demotion port for domains.moderation.
package api

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
)

const (
	// Sensitive word action tiers (matching contracts/infra/contentfilter).
	TierReject         = string(contentfilter.ActionReject)
	TierMask           = string(contentfilter.ActionMask)
	TierPostThenReview = string(contentfilter.ActionPostThenReview)
	TierSilentQueue    = string(contentfilter.ActionSilentQueue)

	// Moderation case statuses.
	CaseStatusOpen      = "open"
	CaseStatusInReview  = "in_review"
	CaseStatusResolved  = "resolved"
	CaseStatusDismissed = "dismissed"

	// Moderation case resolution decisions.
	DecisionDismiss            = "dismiss"
	DecisionRemoveContent      = "remove_content"
	DecisionRestrictCapability = "restrict_capability"
	DecisionDeductCredit       = "deduct_credit"

	// QA sample statuses and verdicts.
	QAStatusPending    = "pending"
	QAStatusReviewed   = "reviewed"
	QAVerdictAccurate  = "accurate"
	QAVerdictOverturned = "overturned"

	// Fine-grained single-capability restriction identifiers.
	CapDanmaku         = "danmaku"
	CapProfileEdit     = "profile_edit"
	CapDM              = "dm"
	CapComment         = "comment"
	CapPost            = "post"
	CapRecommendDemote = "recommend_demote"
	CapUpload          = "upload"
	CapReport          = "report"

	// Penalty notice statuses.
	PenaltyStatusActive     = "active"
	PenaltyStatusOverturned = "overturned"
	PenaltyStatusExpired    = "expired"

	// Appeal statuses and decisions.
	AppealStatusPending  = "pending"
	AppealStatusApproved = "approved"
	AppealStatusRejected = "rejected"

	// Jury membership and case states.
	JuryMemberActive    = "active"
	JuryMemberSuspended = "suspended"
	JuryCaseOpen        = "open"
	JuryCaseSettled     = "settled"
	JuryVerdictViolation    = "violation"
	JuryVerdictNoViolation  = "no_violation"
	JuryVerdictAbstain      = "abstain"
	JuryVerdictInconclusive = "inconclusive"

	// Community Notes classifications, ratings, and publication states.
	NoteClassMisleading    = "misleading_or_missing_context"
	NoteClassNotMisleading = "not_misleading"

	NoteStatusNeedsMoreRatings = "needs_more_ratings"
	NoteStatusHelpful          = "helpful"
	NoteStatusNotHelpful       = "not_helpful"

	RatingHelpful         = "helpful"
	RatingSomewhatHelpful = "somewhat_helpful"
	RatingNotHelpful      = "not_helpful"
)

var (
	ErrNotFound            = errors.New("moderation resource not found")
	ErrTargetNotFound      = errors.New("reported target not found")
	ErrInvalidInput        = errors.New("invalid moderation input")
	ErrInvalidState        = errors.New("invalid moderation state transition")
	ErrForbidden           = errors.New("moderation action forbidden")
	ErrConflict            = errors.New("moderation resource conflict")
	ErrLeaseConflict       = errors.New("moderation case is leased by another reviewer")
	ErrDuplicateReport     = errors.New("duplicate report for open case")
	ErrDuplicateWord       = errors.New("sensitive word already exists")
	ErrDuplicateAppeal     = errors.New("appeal already exists for penalty")
	ErrAppealExpired       = errors.New("appeal deadline has passed")
	ErrJuryIneligible      = errors.New("account is ineligible for discipline jury")
	ErrJurySelfJudge       = errors.New("juror cannot judge own content or report")
	ErrAlreadyVoted        = errors.New("juror already voted on this case")
	ErrAlreadyRated        = errors.New("rater already rated this community note")
	ErrCannotRateOwnNote   = errors.New("author cannot rate own community note")
	ErrCapabilityDenied    = errors.New("capability is currently restricted")
	ErrLimitExceeded       = errors.New("moderation batch or quota limit exceeded")
	ErrStorageUnavailable  = errors.New("moderation storage unavailable")
)

var monthPattern = regexp.MustCompile(`^(20[0-9]{2})-(0[1-9]|1[0-2])$`)

// ValidTier reports whether tier is one of the four sensitive word enforcement tiers.
func ValidTier(tier string) bool {
	switch tier {
	case TierReject, TierMask, TierPostThenReview, TierSilentQueue:
		return true
	default:
		return false
	}
}

// ValidCapability reports whether cap is one of the eight fine-grained restriction capabilities.
func ValidCapability(capName string) bool {
	switch capName {
	case CapDanmaku, CapProfileEdit, CapDM, CapComment, CapPost, CapRecommendDemote, CapUpload, CapReport:
		return true
	default:
		return false
	}
}

// AllCapabilities returns the canonical ordered list of supported fine-grained capabilities.
func AllCapabilities() []string {
	return []string{
		CapDanmaku,
		CapProfileEdit,
		CapDM,
		CapComment,
		CapPost,
		CapRecommendDemote,
		CapUpload,
		CapReport,
	}
}

// ValidCaseStatus reports whether status is a known moderation case status.
func ValidCaseStatus(status string) bool {
	switch status {
	case CaseStatusOpen, CaseStatusInReview, CaseStatusResolved, CaseStatusDismissed:
		return true
	default:
		return false
	}
}

// ValidDecision reports whether decision is a valid moderation adjudication decision.
func ValidDecision(decision string) bool {
	switch decision {
	case DecisionDismiss, DecisionRemoveContent, DecisionRestrictCapability, DecisionDeductCredit:
		return true
	default:
		return false
	}
}

// ValidReportReason reports whether category is a recognized user report reason category.
func ValidReportReason(category string) bool {
	switch category {
	case "spam", "harassment", "hate_speech", "violence", "pornography", "illegal", "misinformation", "copyright", "privacy", "impersonation", "other":
		return true
	default:
		return false
	}
}

// BasePriorityForReason returns the initial queue priority weight for a report category.
func BasePriorityForReason(category string) int {
	switch category {
	case "illegal", "violence":
		return 40
	case "pornography", "hate_speech", "privacy":
		return 30
	case "harassment", "misinformation", "impersonation":
		return 20
	default:
		return 10
	}
}

// ValidQAVerdict reports whether verdict is a recognized QA review outcome.
func ValidQAVerdict(verdict string) bool {
	return verdict == QAVerdictAccurate || verdict == QAVerdictOverturned
}

// ValidJuryVoteVerdict reports whether verdict is a valid individual juror vote.
func ValidJuryVoteVerdict(verdict string) bool {
	switch verdict {
	case JuryVerdictViolation, JuryVerdictNoViolation, JuryVerdictAbstain:
		return true
	default:
		return false
	}
}

// ValidNoteClassification reports whether classification is valid for a community note.
func ValidNoteClassification(c string) bool {
	return c == NoteClassMisleading || c == NoteClassNotMisleading
}

// ValidNoteRating reports whether helpfulness is valid for rating a community note.
func ValidNoteRating(h string) bool {
	switch h {
	case RatingHelpful, RatingSomewhatHelpful, RatingNotHelpful:
		return true
	default:
		return false
	}
}

// ValidMonthFormat reports whether month matches YYYY-MM with a valid calendar month.
func ValidMonthFormat(month string) bool {
	return monthPattern.MatchString(month)
}

// ValidateSourceURL verifies that a community note citation URL uses http/https with a host.
func ValidateSourceURL(raw string) (string, bool) {
	u := strings.TrimSpace(raw)
	if u == "" || len(u) > 2048 {
		return "", false
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return "", false
	}
	return parsed.String(), true
}

// DemotionChecker is the narrow port provided as "moderation.demotion@1".
type DemotionChecker interface {
	IsDemoted(ctx context.Context, accountID string) (bool, error)
}

// --- 1. Sensitive Words ---

// SensitiveWord represents one site-wide tiered sensitive word rule.
type SensitiveWord struct {
	WordID      string
	Word        string
	Tier        string
	Category    string
	Replacement string
	Enabled     bool
	CreatedBy   string
	UpdatedBy   string
	CreatedAt   int64
	UpdatedAt   int64
}

// SensitiveWordInput holds fields for creating or importing a sensitive word rule.
type SensitiveWordInput struct {
	Word        string
	Tier        string
	Category    string
	Replacement string
	Enabled     *bool
	ActorID     string
	Now         int64
}

// SensitiveWordPatch holds mutable fields for updating an existing sensitive word rule.
type SensitiveWordPatch struct {
	Word        *string
	Tier        *string
	Category    *string
	Replacement *string
	Enabled     *bool
	ActorID     string
	Now         int64
}

// SensitiveWordQuery filters paginated sensitive word listings.
type SensitiveWordQuery struct {
	Tier     string
	Category string
	Keyword  string
	Enabled  *bool
	Page     int
	PageSize int
}

// SensitiveWordDryRun holds the live dry-run evaluation outcome for an admin test input.
type SensitiveWordDryRun struct {
	Original      string
	Normalized    string
	EffectiveTier string
	Sanitized     string
	MatchedWords  []string
	Categories    []string
}

// --- 2 & 3. Moderation Cases, Reports, Actions & QA Sampling ---

// ModerationCase aggregates merged user reports against one target entity.
type ModerationCase struct {
	CaseID          string
	TargetType      string
	TargetID        string
	SubjectAccountID string
	SubjectUID      int64
	Status          string
	PriorityScore   int
	Escalated       bool
	EscalatedAt     int64
	ReportCount     int64
	ReasonCounts    map[string]int64
	Snapshot        content.ModerationSnapshot
	LeasedBy        string
	LeasedAt        int64
	LeaseExpiresAt  int64
	Decision        string
	ResolutionNote  string
	ViolationClause string
	ResolvedBy      string
	ResolvedAt      int64
	CreatedAt       int64
	UpdatedAt       int64
}

// CaseQuery specifies filtering and sorting for the admin moderation priority queue.
type CaseQuery struct {
	Status      string
	TargetType  string
	MinPriority int
	Query       string
	Sort        string // "priority" | "latest"
	Page        int
	PageSize    int
}

// UserReport records one user's report linked to a moderation case.
type UserReport struct {
	ReportID          string
	CaseID            string
	ReporterAccountID string
	ReporterUID       int64
	TargetType        string
	TargetID          string
	ReasonCategory    string
	Description       string
	EvidenceKeys      []string
	CreatedAt         int64
}

// UserReportWithReceipt joins a reporter's submission with current case resolution receipt.
type UserReportWithReceipt struct {
	Report         UserReport
	CaseStatus     string
	CaseDecision   string
	ResolutionNote string
	ResolvedAt     int64
}

// SubmitReportInput carries validated fields for submitting a user report.
type SubmitReportInput struct {
	ReporterAccountID string
	ReporterUID       int64
	TargetType        string
	TargetID          string
	ReasonCategory    string
	Description       string
	EvidenceKeys      []string
	Now               int64
}

// SubmitReportOutcome reports the created user report and merged/created case state.
type SubmitReportOutcome struct {
	Report    UserReport
	Case      ModerationCase
	Escalated bool
}

// ModerationAction is an immutable audit trail entry for every moderator or jury decision.
type ModerationAction struct {
	ActionID         string
	CaseID           string
	TargetType       string
	TargetID         string
	SubjectAccountID string
	ActorAccountID   string
	Decision         string
	Reason           string
	ViolationClause  string
	Capability       string
	DurationSeconds  int64
	CreditDelta      int
	CreatedAt        int64
}

// CaseDetail bundles a moderation case with its reports and immutable action history.
type CaseDetail struct {
	Case    ModerationCase
	Reports []UserReport
	Actions []ModerationAction
}

// ResolveCaseInput carries adjudication parameters for resolving a moderation case.
type ResolveCaseInput struct {
	CaseID          string
	ReviewerID      string
	ReviewerUID     int64
	Decision        string
	Reason          string
	ViolationClause string
	Capability      string
	DurationSeconds int64
	CreditDelta     int
	Now             int64
}

// BatchResolveFailure captures one per-case error code within a bounded batch resolve.
type BatchResolveFailure struct {
	CaseID string
	Code   string
}

// BatchResolveOutcome summarizes a bounded batch adjudication run.
type BatchResolveOutcome struct {
	Succeeded []ModerationCase
	Failed    []BatchResolveFailure
}

// QASample records one randomly drawn QA audit sample of a resolved moderation case.
type QASample struct {
	SampleID          string
	CaseID            string
	OriginalReviewer  string
	OriginalDecision  string
	TargetType        string
	TargetID          string
	Status            string // "pending" | "reviewed"
	Verdict           string // "" | "accurate" | "overturned"
	QAReviewerID      string
	Note              string
	DrawnAt           int64
	ReviewedAt        int64
}

// QASampleQuery filters QA sampling queue queries.
type QASampleQuery struct {
	Status           string
	OriginalReviewer string
	Verdict          string
	Page             int
	PageSize         int
}

// ReviewerQAStats summarizes QA audit accuracy metrics for one reviewer or globally.
type ReviewerQAStats struct {
	ReviewerAccountID string
	TotalSamples      int64
	ReviewedCount     int64
	AccurateCount     int64
	OverturnedCount   int64
	AccuracyRate      float64
}

// --- 4. Fine-Grained Single-Capability Restrictions ---

// CapabilityRestriction records one active or historical single-capability restriction.
type CapabilityRestriction struct {
	RestrictionID   string
	AccountID       string
	UID             int64
	Capability      string
	Reason          string
	ViolationClause string
	IssuedBy        string
	IssuedAt        int64
	ExpiresAt       *int64 // nil = permanent
	RevokedAt       *int64
	RevokedBy       string
	PenaltyID       string
}

// IsActiveAt reports whether the restriction is in effect at nowMillis.
func (r CapabilityRestriction) IsActiveAt(nowMillis int64) bool {
	if r.RevokedAt != nil && *r.RevokedAt > 0 {
		return false
	}
	if r.ExpiresAt != nil && *r.ExpiresAt > 0 && *r.ExpiresAt <= nowMillis {
		return false
	}
	return true
}

// SetCapabilityRestrictionInput carries admin parameters for restricting one capability.
type SetCapabilityRestrictionInput struct {
	AccountID       string
	UID             int64
	Capability      string
	Reason          string
	ViolationClause string
	DurationSeconds int64 // <=0 means permanent
	CreditDelta     int   // optional credit deduction (stored as negative ledger delta)
	IssuedBy        string
	IssuedByUID     int64
	CaseID          string
	TargetType      string
	TargetID        string
	Now             int64
}

// --- 5. Credit Score, Ledger, Penalty Notices, Appeals & Monthly Transparency ---

// CreditScore holds an account's current community credit score state.
type CreditScore struct {
	AccountID      string
	UID            int64
	Score          int
	LastPenaltyAt  int64
	LastRecoveryAt int64
	UpdatedAt      int64
}

// CreditScoreStatus augments CreditScore with configured bounds and next recovery info.
type CreditScoreStatus struct {
	AccountID               string
	UID                     int64
	Score                   int
	MinScore                int
	MaxScore                int
	Standing                string // "excellent" | "good" | "warning" | "restricted"
	ActiveRestrictionsCount int
	LastPenaltyAt           int64
	LastRecoveryAt          int64
	NextRecoveryAt          int64
	UpdatedAt               int64
}

// CreditLedgerEntry is an immutable record of one credit score adjustment.
type CreditLedgerEntry struct {
	LedgerID       string
	AccountID      string
	UID            int64
	Delta          int
	BalanceAfter   int
	Reason         string
	RefType        string // "case" | "restriction" | "admin_adjust" | "appeal" | "clean_recovery"
	RefID          string
	ActorAccountID string
	CreatedAt      int64
}

// AdjustCreditInput specifies a credit score delta operation.
type AdjustCreditInput struct {
	AccountID          string
	UID                int64
	Delta              int
	Reason             string
	ViolationClause    string
	RefType            string
	RefID              string
	ActorAccountID     string
	ActorUID           int64
	IssuePenaltyNotice bool
	Now                int64
}

// PenaltyNotice records a formal governance sanction notice delivered to a user.
type PenaltyNotice struct {
	PenaltyID            string
	AccountID            string
	UID                  int64
	CaseID               string
	TargetType           string
	TargetID             string
	ViolationClause      string
	Reason               string
	Capability           string
	RestrictionID        string
	RestrictionExpiresAt *int64
	CreditDelta          int
	AppealDeadline       int64
	Status               string // "active" | "overturned" | "expired"
	IssuedBy             string
	CreatedAt            int64
	UpdatedAt            int64
}

// ModerationAppeal represents a user's evidence-backed appeal against a penalty notice.
type ModerationAppeal struct {
	AppealID          string
	PenaltyID         string
	AccountID         string
	UID               int64
	Statement         string
	EvidenceAssetKeys []string
	Status            string // "pending" | "approved" | "rejected"
	ReviewerID        string
	ResolutionNote    string
	CreatedAt         int64
	ReviewedAt        int64
}

// SubmitAppealInput carries fields for submitting a penalty appeal.
type SubmitAppealInput struct {
	PenaltyID         string
	AccountID         string
	UID               int64
	Statement         string
	EvidenceAssetKeys []string
	Now               int64
}

// ResolveAppealInput carries admin fields for approving or rejecting an appeal.
type ResolveAppealInput struct {
	AppealID       string
	ReviewerID     string
	ReviewerUID    int64
	Decision       string // "approve" | "reject"
	ResolutionNote string
	Now            int64
}

// MonthlyTransparencyReport holds strictly non-PII aggregated monthly governance statistics.
type MonthlyTransparencyReport struct {
	Month                              string
	TotalReports                       int64
	ResolvedCases                      int64
	DismissedCases                     int64
	ResolvedByCategory                 map[string]int64
	ResolvedByDecision                 map[string]int64
	CapabilityRestrictionsIssued       int64
	CapabilityRestrictionsByCapability map[string]int64
	JuryCasesSettled                   int64
	JuryViolationCount                 int64
	JuryNoViolationCount               int64
	AppealsReviewed                    int64
	AppealsApproved                    int64
	AppealOverturnRate                 float64
	CommunityNotesPublished            int64
}

// --- 6. Crowdsourced Discipline Jury ---

// JuryMember tracks an account's membership and voting accuracy in the Discipline Jury.
type JuryMember struct {
	AccountID       string
	UID             int64
	Status          string // "active" | "suspended"
	TotalVotes      int64
	ConsensusVotes  int64
	JoinedAt        int64
	UpdatedAt       int64
}

// JuryStatusSummary describes a user's current Discipline Jury eligibility and statistics.
type JuryStatusSummary struct {
	Member             *JuryMember
	Eligible           bool
	IneligibleReason   string
	CurrentCreditScore int
	MinCreditScore     int
	ActivePenaltyCount int
}

// JuryCase represents an anonymized disputed content case dispatched to the Discipline Jury.
type JuryCase struct {
	JuryCaseID        string
	SourceCaseID      string
	TargetType        string
	TargetID          string
	SubjectAccountID  string // Private for enforcement & self-judging exclusion; NEVER exposed to jurors!
	ReporterAccountIDs []string
	ReasonCategory    string
	ScrubbedTitle     string
	ScrubbedBody      string
	ScrubbedContext   string
	Status            string // "open" | "settled"
	FinalVerdict      string // "" | "violation" | "no_violation" | "inconclusive"
	ViolationVotes    int
	NoViolationVotes  int
	AbstainVotes      int
	TotalVotes        int
	CreatedBy         string
	CreatedAt         int64
	SettledAt         int64
}

// CreateJuryCaseInput carries admin fields for escalating a disputed case to the Discipline Jury.
type CreateJuryCaseInput struct {
	SourceCaseID   string
	TargetType     string
	TargetID       string
	Title          string
	Body           string
	ContextText    string
	ReasonCategory string
	ActorID        string
	Now            int64
}

// JuryVote records one juror's vote on a jury case.
type JuryVote struct {
	VoteID         string
	JuryCaseID     string
	JurorAccountID string
	Verdict        string // "violation" | "no_violation" | "abstain"
	ReasonTag      string
	CreatedAt      int64
}

// CastJuryVoteInput carries fields for casting a Discipline Jury vote.
type CastJuryVoteInput struct {
	JuryCaseID     string
	JurorAccountID string
	JurorUID       int64
	Verdict        string
	ReasonTag      string
	Now            int64
}

// CastJuryVoteOutcome reports the saved vote and updated (possibly settled) jury case.
type CastJuryVoteOutcome struct {
	Vote    JuryVote
	Case    JuryCase
	Settled bool
}

// --- 7. Community Notes & Bridging Consensus ---

// CommunityNote represents a community-authored contextual note attached to a work.
type CommunityNote struct {
	NoteID             string
	TargetType         string
	TargetRef          string
	AuthorAccountID    string
	AuthorUID          int64
	Summary            string
	Classification     string // "misleading_or_missing_context" | "not_misleading"
	Sources            []string
	Status             string // "needs_more_ratings" | "helpful" | "not_helpful"
	TotalRaters        int
	HelpfulCount       int
	SomewhatCount      int
	NotHelpfulCount    int
	TotalHelpfulRatio  float64
	GroupACount        int
	GroupAHelpfulRatio float64
	GroupBCount        int
	GroupBHelpfulRatio float64
	PublishedAt        int64
	CreatedAt          int64
	UpdatedAt          int64
}

// CreateCommunityNoteInput carries fields for authoring a new community note.
type CreateCommunityNoteInput struct {
	TargetType      string
	TargetRef       string
	AuthorAccountID string
	AuthorUID       int64
	Summary         string
	Classification  string
	Sources         []string
	Now             int64
}

// CommunityNoteRating records one rater's evaluation of a community note.
type CommunityNoteRating struct {
	RatingID       string
	NoteID         string
	RaterAccountID string
	Helpfulness    string // "helpful" | "somewhat_helpful" | "not_helpful"
	Tags           []string
	FactorScore    *float64 // Optional explicit viewpoint factor in [-1, +1]
	CreatedAt      int64
}

// RateCommunityNoteInput carries fields for rating a community note.
type RateCommunityNoteInput struct {
	NoteID         string
	RaterAccountID string
	Helpfulness    string
	Tags           []string
	FactorScore    *float64
	Now            int64
}

// RateCommunityNoteOutcome returns the persisted rating and recalculated bridging consensus note state.
type RateCommunityNoteOutcome struct {
	Rating CommunityNoteRating
	Note   CommunityNote
}

// UserGovernanceSummary aggregates a user's credit score, recent ledger, penalties, and capability restrictions.
type UserGovernanceSummary struct {
	AccountID    string
	UID          int64
	CreditScore  CreditScoreStatus
	CreditLedger []CreditLedgerEntry
	Penalties    []PenaltyNotice
	Restrictions []CapabilityRestriction
}

// --- Export Bundle ---

// ExportBundle aggregates one account's governance and moderation data for GDPR/personal export.
type ExportBundle struct {
	Reports      []UserReport
	Restrictions []CapabilityRestriction
	CreditScore  CreditScore
	CreditLedger []CreditLedgerEntry
	Penalties    []PenaltyNotice
	Appeals      []ModerationAppeal
	JuryMember   *JuryMember
	JuryVotes    []JuryVote
	Notes        []CommunityNote
	NoteRatings  []CommunityNoteRating
}

// --- Persistence Contract ---

// Store is the private persistence contract strictly owned by domains.moderation.
type Store interface {
	// 1. Sensitive words
	ListSensitiveWords(ctx context.Context, q SensitiveWordQuery) ([]SensitiveWord, int64, error)
	ListAllEnabledSensitiveWords(ctx context.Context) ([]SensitiveWord, error)
	CreateSensitiveWord(ctx context.Context, in SensitiveWordInput) (SensitiveWord, error)
	BulkUpsertSensitiveWords(ctx context.Context, items []SensitiveWordInput) (created int, updated int, err error)
	UpdateSensitiveWord(ctx context.Context, wordID string, patch SensitiveWordPatch) (SensitiveWord, error)
	DeleteSensitiveWord(ctx context.Context, wordID string) error

	// 2 & 3. Cases, reports, actions & QA samples
	SubmitReportAndMergeCase(ctx context.Context, report UserReport, snapshot content.ModerationSnapshot, basePriority int, escalationThreshold int, now int64) (SubmitReportOutcome, error)
	ListMyReports(ctx context.Context, reporterAccountID string, status string, page, pageSize int) ([]UserReportWithReceipt, int64, error)
	ListCases(ctx context.Context, q CaseQuery) ([]ModerationCase, int64, error)
	GetCase(ctx context.Context, caseID string) (ModerationCase, error)
	GetCaseDetail(ctx context.Context, caseID string) (CaseDetail, error)
	ClaimCaseLease(ctx context.Context, caseID, reviewerID string, leaseTTLMs, now int64) (ModerationCase, error)
	ReleaseCaseLease(ctx context.Context, caseID, reviewerID string, now int64) (ModerationCase, error)
	ResolveCaseRecord(ctx context.Context, caseID, reviewerID, decision, reason, violationClause string, now int64) (ModerationCase, []string, error)
	RecordAction(ctx context.Context, action ModerationAction) (ModerationAction, error)
	ListUnsampledResolvedCases(ctx context.Context, reviewerAccountID string, limit int) ([]ModerationCase, error)
	InsertQASamples(ctx context.Context, samples []QASample) ([]QASample, error)
	ListQASamples(ctx context.Context, q QASampleQuery) ([]QASample, int64, error)
	ReviewQASample(ctx context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (QASample, error)
	GetReviewerQAStats(ctx context.Context, reviewerAccountID string) (ReviewerQAStats, error)

	// 4. Capability restrictions
	UpsertCapabilityRestriction(ctx context.Context, r CapabilityRestriction) (CapabilityRestriction, error)
	RevokeCapabilityRestriction(ctx context.Context, accountID, capability, revokedBy string, now int64) (bool, error)
	GetActiveCapabilityRestriction(ctx context.Context, accountID, capability string, now int64) (CapabilityRestriction, bool, error)
	ListCapabilityRestrictions(ctx context.Context, accountID string, includeExpired bool, now int64) ([]CapabilityRestriction, error)

	// 5. Credit score, ledger, penalties, appeals & transparency
	GetCreditScore(ctx context.Context, accountID string, initialScore int) (CreditScore, error)
	ApplyCreditDelta(ctx context.Context, accountID string, uid int64, delta, initialScore, minScore, maxScore int, reason, refType, refID, actorID string, markPenalty, markRecovery bool, now int64) (CreditScore, CreditLedgerEntry, error)
	ListCreditLedger(ctx context.Context, accountID string, page, pageSize int) ([]CreditLedgerEntry, int64, error)
	CreatePenaltyNotice(ctx context.Context, p PenaltyNotice) (PenaltyNotice, error)
	GetPenaltyNotice(ctx context.Context, penaltyID string) (PenaltyNotice, error)
	ListPenaltyNotices(ctx context.Context, accountID string, page, pageSize int) ([]PenaltyNotice, int64, error)
	UpdatePenaltyStatus(ctx context.Context, penaltyID, status string, now int64) error
	CountActivePenalties(ctx context.Context, accountID string, now int64) (int, error)
	CreateAppeal(ctx context.Context, a ModerationAppeal) (ModerationAppeal, error)
	GetAppeal(ctx context.Context, appealID string) (ModerationAppeal, error)
	ListMyAppeals(ctx context.Context, accountID string, page, pageSize int) ([]ModerationAppeal, int64, error)
	ListAdminAppeals(ctx context.Context, status string, page, pageSize int) ([]ModerationAppeal, int64, error)
	ResolveAppealRecord(ctx context.Context, appealID, reviewerID, status, note string, now int64) (ModerationAppeal, error)
	AggregateMonthlyTransparency(ctx context.Context, month string, startMs, endMs int64) (MonthlyTransparencyReport, error)

	// 6. Discipline Jury
	UpsertJuryMember(ctx context.Context, m JuryMember) (JuryMember, error)
	GetJuryMember(ctx context.Context, accountID string) (JuryMember, bool, error)
	CreateJuryCase(ctx context.Context, jc JuryCase) (JuryCase, error)
	GetJuryCase(ctx context.Context, juryCaseID string) (JuryCase, error)
	ListOpenJuryCasesForJuror(ctx context.Context, jurorAccountID string, limit int) ([]JuryCase, error)
	RecordJuryVote(ctx context.Context, vote JuryVote) (JuryVote, JuryCase, error)
	TrySettleJuryCase(ctx context.Context, juryCaseID, finalVerdict string, now int64) (JuryCase, bool, error)
	RecordJurorConsensusOutcome(ctx context.Context, juryCaseID, finalVerdict string, now int64) error

	// 7. Community Notes
	CreateCommunityNote(ctx context.Context, note CommunityNote) (CommunityNote, error)
	GetCommunityNote(ctx context.Context, noteID string) (CommunityNote, error)
	ListCommunityNotes(ctx context.Context, targetType, targetRef string, includePending bool) ([]CommunityNote, error)
	CreateCommunityNoteRating(ctx context.Context, rating CommunityNoteRating) (CommunityNoteRating, error)
	ListRatingsForNote(ctx context.Context, noteID string) ([]CommunityNoteRating, error)
	ListRecentCommunityNoteRatings(ctx context.Context, limit int) ([]CommunityNoteRating, error)
	UpdateCommunityNoteConsensus(ctx context.Context, note CommunityNote) (CommunityNote, error)

	// 8. Export & Cleanup
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// Engine defines the domain orchestration contract consumed by HTTP handlers.
type Engine interface {
	// 1. Sensitive words
	ListSensitiveWords(ctx context.Context, q SensitiveWordQuery) ([]SensitiveWord, int64, error)
	AddSensitiveWord(ctx context.Context, in SensitiveWordInput) (SensitiveWord, error)
	ImportSensitiveWords(ctx context.Context, items []SensitiveWordInput) (created int, updated int, err error)
	UpdateSensitiveWord(ctx context.Context, wordID string, patch SensitiveWordPatch) (SensitiveWord, error)
	DeleteSensitiveWord(ctx context.Context, wordID, actorID string) error
	DryRunSensitiveWords(ctx context.Context, text string) (SensitiveWordDryRun, error)
	ReloadSensitiveWords(ctx context.Context) error

	// 2 & 3. Cases, reports & QA sampling
	SubmitReport(ctx context.Context, in SubmitReportInput) (SubmitReportOutcome, error)
	ListMyReports(ctx context.Context, reporterAccountID, status string, page, pageSize int) ([]UserReportWithReceipt, int64, error)
	ListCases(ctx context.Context, q CaseQuery) ([]ModerationCase, int64, error)
	GetCaseDetail(ctx context.Context, caseID string) (CaseDetail, error)
	ClaimCase(ctx context.Context, caseID, reviewerID string, now int64) (ModerationCase, error)
	ReleaseCase(ctx context.Context, caseID, reviewerID string, now int64) (ModerationCase, error)
	ResolveCase(ctx context.Context, in ResolveCaseInput) (ModerationCase, error)
	BatchResolveCases(ctx context.Context, caseIDs []string, base ResolveCaseInput) (BatchResolveOutcome, error)
	DrawQASamples(ctx context.Context, reviewerAccountID string, overrideRate *float64, limit int, actorID string, now int64) ([]QASample, error)
	ListQASamples(ctx context.Context, q QASampleQuery) ([]QASample, int64, ReviewerQAStats, error)
	ReviewQASample(ctx context.Context, sampleID, qaReviewerID, verdict, note string, now int64) (QASample, ReviewerQAStats, error)

	// 4. Capability restrictions
	SetCapabilityRestriction(ctx context.Context, in SetCapabilityRestrictionInput) (CapabilityRestriction, *PenaltyNotice, error)
	RevokeCapabilityRestriction(ctx context.Context, accountID, capability, actorID string, now int64) error
	ListCapabilityRestrictions(ctx context.Context, accountID string, includeExpired bool, now int64) ([]CapabilityRestriction, error)
	CheckCapability(ctx context.Context, accountID, capability string, now int64) (allowed bool, reason string, expiresAt *int64, err error)

	// 5. Credit score, penalties, appeals & transparency
	GetCreditScoreStatus(ctx context.Context, accountID string, uid int64, now int64) (CreditScoreStatus, error)
	ListCreditLedger(ctx context.Context, accountID string, page, pageSize int) ([]CreditLedgerEntry, int64, error)
	AdjustCreditScore(ctx context.Context, in AdjustCreditInput) (CreditScore, CreditLedgerEntry, *PenaltyNotice, error)
	ListMyPenalties(ctx context.Context, accountID string, page, pageSize int) ([]PenaltyNotice, int64, error)
	SubmitAppeal(ctx context.Context, in SubmitAppealInput) (ModerationAppeal, error)
	ListMyAppeals(ctx context.Context, accountID string, page, pageSize int) ([]ModerationAppeal, int64, error)
	ListAdminAppeals(ctx context.Context, status string, page, pageSize int) ([]ModerationAppeal, int64, error)
	ResolveAppeal(ctx context.Context, in ResolveAppealInput) (ModerationAppeal, error)
	GetMonthlyTransparency(ctx context.Context, month string) (MonthlyTransparencyReport, error)

	// 6. Discipline Jury
	ApplyJury(ctx context.Context, accountID string, uid int64, now int64) (JuryStatusSummary, error)
	GetJuryStatus(ctx context.Context, accountID string, uid int64, now int64) (JuryStatusSummary, error)
	CreateJuryCase(ctx context.Context, in CreateJuryCaseInput) (JuryCase, error)
	NextJuryCase(ctx context.Context, jurorAccountID string, jurorUID int64, now int64) (*JuryCase, error)
	VoteJuryCase(ctx context.Context, in CastJuryVoteInput) (CastJuryVoteOutcome, error)

	// 7. Community Notes
	CreateCommunityNote(ctx context.Context, in CreateCommunityNoteInput) (CommunityNote, error)
	ListCommunityNotes(ctx context.Context, targetType, targetRef string, includePending bool) ([]CommunityNote, error)
	RateCommunityNote(ctx context.Context, in RateCommunityNoteInput) (RateCommunityNoteOutcome, error)
}
