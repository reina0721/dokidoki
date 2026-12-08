// Package api defines pure domain models, constants, sentinel errors, and the
// persistence contract owned by domains.qa.
package api

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	// Asset purpose registered in domains.assets.
	PurposeQAImage = "qa-image"

	// Question lifecycle statuses.
	QuestionStatusOpen     = "open"
	QuestionStatusResolved = "resolved"
	QuestionStatusClosed   = "closed"
	QuestionStatusDeleted  = "deleted"

	// Bounty escrow lifecycle statuses persisted on qa-questions.
	BountyStatusNone             = "none"
	BountyStatusHeld             = "held"
	BountyStatusSettledAccepted  = "settled_accepted"
	BountyStatusSettledAutoSplit = "settled_auto_split"
	BountyStatusRefunded         = "refunded"

	// Answer lifecycle statuses.
	AnswerStatusActive  = "active"
	AnswerStatusDeleted = "deleted"

	// Collapse reason classifications.
	CollapseReasonLowQualityRatio = "low_quality_ratio"
	CollapseReasonModerator       = "moderator"

	// Timeout zero-eligible bounty disposition policies.
	ZeroEligibleRefund   = "refund"
	ZeroEligibleTreasury = "treasury"

	// Question listing sort modes.
	QuestionSortLatest = "latest"
	QuestionSortHot    = "hot"
	QuestionSortBounty = "bounty"

	// Answer listing sort modes.
	AnswerSortWeighted = "weighted"
	AnswerSortLatest   = "latest"
	AnswerSortVotes    = "votes"

	// Vote directions.
	VoteUp   = "up"
	VoteDown = "down"

	// Job queue kinds and recurring schedule identifiers.
	JobKindBountyExpire   = "qa.bounty-expire"
	JobKindBountySweep    = "qa.bounty-sweep"
	ScheduleIDBountySweep = "qa.bounty-sweep"

	// Cross-leaf coin escrow constants matching growth.escrow@1.
	CoinReasonBounty      = "bounty"
	SystemTreasuryAccount = "system:treasury"

	// Cross-leaf topic link kind matching topics.ensure@1.
	TopicWorkKindQuestion = "question"

	// Moderation target kinds.
	TargetKindQuestion = "question"
	TargetKindAnswer   = "answer"
)

var (
	ErrQuestionNotFound        = errors.New("question not found")
	ErrQuestionClosed          = errors.New("question is closed or deleted")
	ErrQuestionAlreadyResolved = errors.New("question already has an accepted answer")
	ErrQuestionHasHeldBounty   = errors.New("question with active held bounty cannot be deleted")
	ErrAnswerNotFound          = errors.New("answer not found")
	ErrAnswerAlreadyExists     = errors.New("user already has an active answer for this question")
	ErrCannotAcceptOwnAnswer   = errors.New("question author cannot accept own answer")
	ErrCannotDeleteAccepted    = errors.New("accepted answer cannot be deleted")
	ErrInvitationAlreadyExists = errors.New("user has already been invited to this question")
	ErrInvitationLimitReached  = errors.New("question invitation limit reached")
	ErrCannotInviteSelf        = errors.New("cannot invite self to answer question")
	ErrAssetOwnershipMismatch  = errors.New("asset ownership mismatch")
	ErrInvalidVote             = errors.New("invalid answer vote value")
	ErrInvalidInput            = errors.New("invalid qa input")
	ErrBountyAlreadySettled    = errors.New("question bounty already settled")
	ErrInsufficientCoins       = errors.New("insufficient virtual coin balance")
	ErrEscrowUnavailable       = errors.New("coin escrow service unavailable")
	ErrConflict                = errors.New("qa state conflict")
	ErrStorageUnavailable      = errors.New("qa storage unavailable")
)

// BountyExpireDedupeKey returns the canonical job deduplication key for a question's delayed expiry job.
func BountyExpireDedupeKey(questionID string) string {
	return "qa:bounty-expire:" + strings.TrimSpace(questionID)
}

// BountyHoldIdempotencyKey returns the idempotency key for holding a question's bounty escrow.
func BountyHoldIdempotencyKey(questionID string) string {
	return "qa:bounty:hold:" + strings.TrimSpace(questionID)
}

// BountyAcceptIdempotencyKey returns the idempotency key for settling a bounty to an accepted answer.
func BountyAcceptIdempotencyKey(questionID string) string {
	return "qa:bounty:accept:" + strings.TrimSpace(questionID)
}

// BountyExpireIdempotencyKey returns the idempotency key for proportional auto-split settlement.
func BountyExpireIdempotencyKey(questionID string) string {
	return "qa:bounty:expire:" + strings.TrimSpace(questionID)
}

// BountyRefundIdempotencyKey returns the idempotency key for refunding a zero-eligible expired bounty.
func BountyRefundIdempotencyKey(questionID string) string {
	return "qa:bounty:refund:" + strings.TrimSpace(questionID)
}

// BountyTreasuryIdempotencyKey returns the idempotency key for settling a zero-eligible expired bounty to treasury.
func BountyTreasuryIdempotencyKey(questionID string) string {
	return "qa:bounty:treasury:" + strings.TrimSpace(questionID)
}

// BountyCompensateIdempotencyKey returns the idempotency key for compensating an escrow hold when question insert fails.
func BountyCompensateIdempotencyKey(questionID string) string {
	return "qa:bounty:compensate:" + strings.TrimSpace(questionID)
}

// BountyEscrowID returns the canonical escrow identifier for a question bounty.
func BountyEscrowID(questionID string) string {
	return "qa-bounty-" + strings.TrimSpace(questionID)
}

// QuestionSupplement records one immutable clarification appended by the question author.
type QuestionSupplement struct {
	SupplementID string
	BodyMarkdown string
	BodyHTML     string
	CreatedAt    int64
}

// BountyPayoutRecord records one recipient share settled from a question's bounty escrow.
type BountyPayoutRecord struct {
	AnswerID           string
	RecipientAccountID string
	RecipientUID       int64
	Amount             int64
	NetVotes           int64
	SettledAt          int64
}

// Question is the canonical domain entity stored in qa-questions.
type Question struct {
	QuestionID       string
	AuthorAccountID  string
	AuthorUID        int64
	Title            string
	BodyMarkdown     string
	BodyHTML         string
	Supplements      []QuestionSupplement
	Topics           []string
	TagIDs           []int64
	ImageKeys        []string
	Status               string
	BountyCoins          int64
	BountyPayerAccountID string
	BountyEscrowID       string
	BountyStatus     string
	BountyExpiresAt  int64
	BountyPayouts    []BountyPayoutRecord
	BountyDecision   BountyDecision
	AcceptedAnswerID string
	AnswerCount      int64
	ViewCount        int64
	HotScore         float64
	CreatedAt        int64
	UpdatedAt        int64
}

// QuestionInvitation records a targeted answer invitation stored in qa-invitations.
type QuestionInvitation struct {
	InvitationID     string
	QuestionID       string
	InviterAccountID string
	InviterUID       int64
	InviteeAccountID string
	InviteeUID       int64
	Message          string
	CreatedAt        int64
}

// Answer is the canonical domain entity stored in qa-answers.
type Answer struct {
	AnswerID             string
	QuestionID           string
	AuthorAccountID      string
	AuthorUID            int64
	BodyMarkdown         string
	BodyHTML             string
	ImageKeys            []string
	CurrentRevision      int
	Upvotes              int64
	Downvotes            int64
	NetVotes             int64
	WeightedScore        float64
	Accepted             bool
	Collapsed            bool
	CollapseReason       string
	CollapsedByModerator bool
	CollapsedByAccountID string
	Status               string
	CreatedAt            int64
	UpdatedAt            int64
}

// AnswerRevision records one immutable revision snapshot stored in qa-answer-revisions.
type AnswerRevision struct {
	AnswerID        string
	QuestionID      string
	RevisionNumber  int
	BodyMarkdown    string
	BodyHTML        string
	ImageKeys       []string
	ChangeSummary   string
	EditorAccountID string
	EditorUID       int64
	CreatedAt       int64
}

// AnswerVote records a single account's upvote (+1) or downvote (-1) on an answer.
type AnswerVote struct {
	AnswerID   string
	QuestionID string
	AccountID  string
	Value      int
	CreatedAt  int64
	UpdatedAt  int64
}

// CreateQuestionInput carries normalized fields for creating a question.
type CreateQuestionInput struct {
	QuestionID      string
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	BodyMarkdown    string
	BodyHTML        string
	Topics          []string
	TagIDs          []int64
	ImageKeys       []string
	BountyCoins          int64
	BountyPayerAccountID string
	BountyEscrowID       string
	BountyStatus    string
	BountyExpiresAt int64
	Now             int64
}

// UpdateQuestionInput carries optional patch fields for a question.
type UpdateQuestionInput struct {
	QuestionID   string
	Title        *string
	BodyMarkdown *string
	BodyHTML     *string
	Topics       []string
	TopicsSet    bool
	TagIDs       []int64
	TagIDsSet    bool
	ImageKeys    []string
	ImageKeysSet bool
	Status       *string
	Now          int64
}

// ListQuestionsQuery filters and paginates questions.
type ListQuestionsQuery struct {
	Topic          string
	TagIDs         []int64
	BountyOnly     bool
	Status         string
	AuthorUID      *int64
	BlockedAuthors []string
	BlockedTagIDs  []int64
	Sort           string
	Page           int
	PageSize       int
}

// AppendSupplementInput appends a clarification supplement onto a question.
type AppendSupplementInput struct {
	QuestionID   string
	BodyMarkdown string
	BodyHTML     string
	Now          int64
}

// CreateInvitationInput creates a targeted answer invitation.
type CreateInvitationInput struct {
	QuestionID       string
	InviterAccountID string
	InviterUID       int64
	InviteeAccountID string
	InviteeUID       int64
	Message          string
	MaxPerQuestion   int
	Now              int64
}

// CreateAnswerInput creates a user's single active answer for a question.
type CreateAnswerInput struct {
	QuestionID      string
	AuthorAccountID string
	AuthorUID       int64
	BodyMarkdown    string
	BodyHTML        string
	ImageKeys       []string
	ChangeSummary   string
	Now             int64
}

// UpdateAnswerInput amends an active answer and appends a new immutable revision.
type UpdateAnswerInput struct {
	AnswerID        string
	EditorAccountID string
	EditorUID       int64
	BodyMarkdown    string
	BodyHTML        string
	ImageKeys       []string
	ImageKeysSet    bool
	ChangeSummary   string
	Now             int64
}

// ListAnswersQuery filters and paginates answers for a question.
type ListAnswersQuery struct {
	QuestionID       string
	Sort             string
	IncludeCollapsed bool
	Page             int
	PageSize         int
}

// VoteAnswerInput applies or removes a user's vote on an answer and recalculates ranking & auto-collapse.
type VoteAnswerInput struct {
	AnswerID                string
	AccountID               string
	Value                   int // +1, -1, or 0 to remove vote
	LowQualityMinDownvotes  int
	LowQualityDownvoteRatio float64
	Now                     int64
}

// VoteAnswerOutcome reports the updated answer and the caller's effective vote.
type VoteAnswerOutcome struct {
	Answer     Answer
	ViewerVote int
}

// AcceptAnswerInput marks a question resolved when no funds remain held.
type AcceptAnswerInput struct {
	QuestionID string
	AnswerID   string
	Now        int64
}

// BountyDecision freezes one settlement request before the first external write.
type BountyDecision struct {
	Key     string
	Payouts []BountyPayoutRecord
}

// BountySettlement projects the authoritative escrow outcome into QA.
type BountySettlement struct {
	QuestionID string
	Status     string
	Payouts    []BountyPayoutRecord
	Now        int64
}

// SetAnswerCollapseInput applies or clears moderator manual collapse state.
type SetAnswerCollapseInput struct {
	AnswerID                string
	Collapsed               bool
	Reason                  string
	ModeratorAccountID      string
	LowQualityMinDownvotes  int
	LowQualityDownvoteRatio float64
	Now                     int64
}

// SpaceQuestionsQuery queries questions authored by one user for space.works@1.
type SpaceQuestionsQuery struct {
	AuthorAccountID string
	Query           string
	Sort            string
	MinCreatedAt    int64
	Limit           int
	CursorTime      int64
	CursorID        string
}

// ExportBundle aggregates all Q&A records owned by one account for dataexport.sources@1.
type ExportBundle struct {
	Questions           []Question
	Answers             []Answer
	Revisions           []AnswerRevision
	Votes               []AnswerVote
	SentInvitations     []QuestionInvitation
	ReceivedInvitations []QuestionInvitation
}

// Store is the persistence contract owned by domains.qa (provided as qa.store@1.0.0).
type Store interface {
	// ID generation helper for pre-hold escrow correlation
	NewID(nowMillis int64) (string, error)

	// Questions CRUD, supplements & invitations
	CreateQuestion(ctx context.Context, in CreateQuestionInput) (Question, error)
	GetQuestion(ctx context.Context, questionID string) (Question, error)
	BatchGetQuestions(ctx context.Context, ids []string) (map[string]Question, error)
	ListQuestions(ctx context.Context, q ListQuestionsQuery) ([]Question, int64, error)
	UpdateQuestion(ctx context.Context, in UpdateQuestionInput) (Question, error)
	DeleteQuestion(ctx context.Context, questionID string, now int64) error
	IncrementQuestionViews(ctx context.Context, questionID string) error
	AppendSupplement(ctx context.Context, in AppendSupplementInput) (Question, QuestionSupplement, error)

	CreateInvitation(ctx context.Context, in CreateInvitationInput) (QuestionInvitation, error)
	ListInvitations(ctx context.Context, questionID string, page, pageSize int) ([]QuestionInvitation, int64, error)

	// Bounty acceptance & timeout settlement persistence
	AcceptAnswer(ctx context.Context, in AcceptAnswerInput) (Question, Answer, error)
	ListExpiredHeldBountyIDs(ctx context.Context, now int64, limit int) ([]string, error)
	ListEligibleBountyAnswers(ctx context.Context, questionID, excludeAuthorAccountID string) ([]Answer, error)
	ClaimBounty(ctx context.Context, questionID string, decision BountyDecision) (Question, error)
	ProjectBounty(ctx context.Context, settlement BountySettlement) (Question, bool, error)
	FindBountyAnswer(ctx context.Context, questionID, accountID string, at int64) (Answer, error)
	BountyAuditCursor(ctx context.Context) (string, error)
	SetBountyAuditCursor(ctx context.Context, afterID string) error

	// Answers CRUD, revisions, voting & moderation collapse
	CreateAnswer(ctx context.Context, in CreateAnswerInput) (Answer, error)
	GetAnswer(ctx context.Context, answerID string) (Answer, error)
	BatchGetAnswers(ctx context.Context, ids []string) (map[string]Answer, error)
	ListAnswers(ctx context.Context, q ListAnswersQuery) ([]Answer, int64, error)
	UpdateAnswer(ctx context.Context, in UpdateAnswerInput) (Answer, AnswerRevision, error)
	DeleteAnswer(ctx context.Context, answerID string, now int64) error
	ListAnswerRevisions(ctx context.Context, answerID string, page, pageSize int) ([]AnswerRevision, int64, error)
	VoteAnswer(ctx context.Context, in VoteAnswerInput) (VoteAnswerOutcome, error)
	BatchGetViewerVotes(ctx context.Context, accountID string, answerIDs []string) (map[string]int, error)
	SetAnswerCollapse(ctx context.Context, in SetAnswerCollapseInput) (Answer, error)

	// Passive cross-leaf contribution queries
	ListSpaceQuestions(ctx context.Context, q SpaceQuestionsQuery) ([]Question, bool, error)
	CountSpaceQuestions(ctx context.Context, q SpaceQuestionsQuery) (int64, error)
	ListFeedQuestions(ctx context.Context, q content.FeedQuery) ([]content.FeedItem, bool, error)
	SearchLocalQA(ctx context.Context, q content.SearchFallbackQuery) ([]content.SearchItem, error)
	ListQuestionsByTagIDs(ctx context.Context, q content.TagContentQuery) ([]content.TagWorkItem, bool, error)
	CountQuestionsByTagIDs(ctx context.Context, tagIDs []int64) (int64, error)

	// Moderation targets hooks
	ModerationSnapshotQuestion(ctx context.Context, questionID string) (content.ModerationSnapshot, bool, error)
	ModerationRemoveQuestion(ctx context.Context, questionID, moderatorID, reason string, now int64) error
	ModerationRestoreQuestion(ctx context.Context, questionID, moderatorID, reason string, now int64) error
	ModerationSnapshotAnswer(ctx context.Context, answerID string) (content.ModerationSnapshot, bool, error)
	ModerationRemoveAnswer(ctx context.Context, answerID, moderatorID, reason string, now int64) error
	ModerationRestoreAnswer(ctx context.Context, answerID, moderatorID, reason string, now int64) error

	// GDPR export & account anonymization cleanup
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
