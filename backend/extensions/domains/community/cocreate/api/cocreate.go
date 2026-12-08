// Package api defines the domain types, store ports, and stable error sentinels
// for domains.cocreate (polls, red/blue debates, structured forms & registration,
// and parent-child remix lineage graphs).
package api

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
)

const (
	PurposePollImage     = "poll-image"
	JobKindExportFormCSV = "cocreate.export-form-csv"

	SelectionModeSingle   = "single"
	SelectionModeMultiple = "multiple"

	PollStatusOpen   = "open"
	PollStatusClosed = "closed"

	DebateStatusOpen    = "open"
	DebateStatusClosed  = "closed"
	DebateStatusSettled = "settled"

	StanceRed  = "red"
	StanceBlue = "blue"
	WinnerDraw = "draw"

	FormKindQuestionnaire     = "questionnaire"
	FormKindEventRegistration = "event_registration"

	FormStatusOpen   = "open"
	FormStatusClosed = "closed"

	QuestionTypeSingleChoice = "single_choice"
	QuestionTypeMultiChoice  = "multi_choice"
	QuestionTypeText         = "text"
	QuestionTypeNumber       = "number"
	QuestionTypeDate         = "date"
	QuestionTypeRating       = "rating"
	QuestionTypeFile         = "file"

	SubmissionStatusSubmitted = "submitted"
	SubmissionStatusCanceled  = "canceled"

	ExportStatusPending   = "pending"
	ExportStatusRunning   = "running"
	ExportStatusCompleted = "completed"
	ExportStatusFailed    = "failed"

	RemixTypeRelay        = "relay"
	RemixTypeCover        = "cover"
	RemixTypeAdaptation   = "adaptation"
	RemixTypeResponse     = "response"
	RemixTypeCollabBranch = "collab_branch"
	RemixTypeRoot         = "root"
)

var (
	ErrNotFound               = errors.New("cocreate resource not found")
	ErrForbidden              = errors.New("cocreate action forbidden")
	ErrInvalidInput           = errors.New("cocreate invalid input")
	ErrConflict               = errors.New("cocreate conflict")
	ErrStorageUnavailable     = errors.New("cocreate storage unavailable")
	ErrAssetOwnershipMismatch = errors.New("cocreate asset ownership mismatch")

	ErrPollClosed       = errors.New("poll is closed")
	ErrPollAlreadyVoted = errors.New("already voted in poll")
	ErrPollAnonymous    = errors.New("poll voter list is hidden for anonymous poll")

	ErrDebateClosed         = errors.New("debate is closed")
	ErrDebateAlreadySettled = errors.New("debate is already settled")
	ErrDebateStanceRequired = errors.New("must pick a debate stance first")
	ErrDebateStanceMismatch = errors.New("stance does not match picked stance")
	ErrDebateSwitchCooldown = errors.New("debate stance switch cooldown active")

	ErrFormClosed           = errors.New("form is closed")
	ErrFormNotOpenYet       = errors.New("form is not open yet")
	ErrFormAlreadySubmitted = errors.New("form already submitted by account")
	ErrQuotaExhausted       = errors.New("event registration quota exhausted")

	ErrRemixCycle         = errors.New("remix parent would form a cycle")
	ErrRemixDepthExceeded = errors.New("remix lineage depth exceeds configured maximum")
	ErrRemixAlreadyLinked = errors.New("work is already linked to a remix parent")
)

// CooldownError wraps ErrDebateSwitchCooldown with the remaining wait time in seconds.
type CooldownError struct {
	RetryAfterSeconds int
}

func (e *CooldownError) Error() string { return ErrDebateSwitchCooldown.Error() }
func (e *CooldownError) Unwrap() error { return ErrDebateSwitchCooldown }

// NormalizeSelectionMode validates and normalizes poll selection mode.
func NormalizeSelectionMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", SelectionModeSingle:
		return SelectionModeSingle, true
	case SelectionModeMultiple:
		return SelectionModeMultiple, true
	default:
		return "", false
	}
}

// NormalizeStance validates red/blue debate stances.
func NormalizeStance(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case StanceRed:
		return StanceRed, true
	case StanceBlue:
		return StanceBlue, true
	default:
		return "", false
	}
}

// NormalizeWinnerStance validates red/blue/draw debate settlement outcomes.
func NormalizeWinnerStance(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case StanceRed:
		return StanceRed, true
	case StanceBlue:
		return StanceBlue, true
	case WinnerDraw:
		return WinnerDraw, true
	default:
		return "", false
	}
}

// NormalizeFormKind validates questionnaire vs event_registration kinds.
func NormalizeFormKind(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", FormKindQuestionnaire:
		return FormKindQuestionnaire, true
	case FormKindEventRegistration:
		return FormKindEventRegistration, true
	default:
		return "", false
	}
}

// NormalizeQuestionType validates structured form question types.
func NormalizeQuestionType(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case QuestionTypeSingleChoice:
		return QuestionTypeSingleChoice, true
	case QuestionTypeMultiChoice:
		return QuestionTypeMultiChoice, true
	case QuestionTypeText:
		return QuestionTypeText, true
	case QuestionTypeNumber:
		return QuestionTypeNumber, true
	case QuestionTypeDate:
		return QuestionTypeDate, true
	case QuestionTypeRating:
		return QuestionTypeRating, true
	case QuestionTypeFile:
		return QuestionTypeFile, true
	default:
		return "", false
	}
}

// NormalizeRemixType validates community relay / remix edge kinds.
func NormalizeRemixType(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RemixTypeRelay:
		return RemixTypeRelay, true
	case RemixTypeCover:
		return RemixTypeCover, true
	case RemixTypeAdaptation:
		return RemixTypeAdaptation, true
	case RemixTypeResponse:
		return RemixTypeResponse, true
	case RemixTypeCollabBranch:
		return RemixTypeCollabBranch, true
	default:
		return "", false
	}
}

// --- 1. Polls ---

type PollOption struct {
	OptionID  string
	Text      string
	ImageKey  string
	VoteCount int64
}

type Poll struct {
	PollID                string
	CreatorAccountID      string
	CreatorUID            int64
	Title                 string
	Description           string
	SelectionMode         string
	MinChoices            int
	MaxChoices            int
	Options               []PollOption
	Anonymous             bool
	HideResultsBeforeVote bool
	ClosesAt              int64
	TotalVoters           int64
	TotalVotes            int64
	Status                string
	CreatedAt             int64
	UpdatedAt             int64
	ClosedAt              int64
}

type PollVote struct {
	PollID    string
	AccountID string
	UID       int64
	OptionIDs []string
	CreatedAt int64
}

type CreatePollInput struct {
	CreatorAccountID      string
	CreatorUID            int64
	Title                 string
	Description           string
	SelectionMode         string
	MinChoices            int
	MaxChoices            int
	Options               []PollOption
	Anonymous             bool
	HideResultsBeforeVote bool
	ClosesAt              int64
	Now                   int64
}

type ListPollsQuery struct {
	Status     string
	CreatorUID int64
	Page       int
	PageSize   int
}

type CastVoteInput struct {
	PollID    string
	AccountID string
	UID       int64
	OptionIDs []string
	Now       int64
}

// --- 2. Red/Blue Stance PK Debates ---

type Debate struct {
	DebateID         string
	CreatorAccountID string
	CreatorUID       int64
	Title            string
	Description      string
	RedLabel         string
	BlueLabel        string
	RedCount         int64
	BlueCount        int64
	Status           string
	WinnerStance     string
	ClosesAt         int64
	CreatedAt        int64
	UpdatedAt        int64
	SettledAt        int64
}

type DebateStance struct {
	DebateID   string
	AccountID  string
	UID        int64
	Stance     string
	SwitchedAt int64
	CreatedAt  int64
	UpdatedAt  int64
}

type DebateComment struct {
	CommentID string
	DebateID  string
	AccountID string
	UID       int64
	Stance    string
	Body      string
	CreatedAt int64
}

type DebateDanmaku struct {
	DanmakuID string
	DebateID  string
	AccountID string
	UID       int64
	Stance    string
	Text      string
	Color     string
	CreatedAt int64
}

type CreateDebateInput struct {
	CreatorAccountID string
	CreatorUID       int64
	Title            string
	Description      string
	RedLabel         string
	BlueLabel        string
	ClosesAt         int64
	Now              int64
}

type ListDebatesQuery struct {
	Status   string
	Page     int
	PageSize int
}

type PickStanceInput struct {
	DebateID        string
	AccountID       string
	UID             int64
	Stance          string
	CooldownMinutes int
	Now             int64
}

type PickStanceResult struct {
	Debate         Debate
	Stance         DebateStance
	Switched       bool
	PreviousStance string
}

type CreateDebateCommentInput struct {
	DebateID  string
	AccountID string
	UID       int64
	Stance    string
	Body      string
	Now       int64
}

type CreateDebateDanmakuInput struct {
	DebateID  string
	AccountID string
	UID       int64
	Stance    string
	Text      string
	Color     string
	Now       int64
}

// --- 3. Structured Questionnaires & Event Registration ---

type FormQuestion struct {
	QuestionID string
	Type       string
	Label      string
	Required   bool
	Options    []string
	Min        *float64
	Max        *float64
	MaxLength  int
}

type Form struct {
	FormID          string
	OwnerAccountID  string
	OwnerUID        int64
	Kind            string
	Title           string
	Description     string
	Questions       []FormQuestion
	MaxQuota        int64
	RegisteredCount int64
	SubmissionCount int64
	OnePerUser      bool
	OpensAt         int64
	ClosesAt        int64
	Status          string
	CreatedAt       int64
	UpdatedAt       int64
	ClosedAt        int64
}

type FormSubmission struct {
	SubmissionID      string
	FormID            string
	AccountID         string
	UID               int64
	Status            string
	EnforceOnePerUser bool
	Answers           map[string]any
	CreatedAt         int64
	UpdatedAt         int64
	CanceledAt        int64
}

type FormExport struct {
	ExportID       string
	FormID         string
	OwnerAccountID string
	Status         string
	JobID          string
	ObjectKey      string
	ContentType    string
	RowCount       int64
	SizeBytes      int64
	ErrorReason    string
	CreatedAt      int64
	UpdatedAt      int64
	CompletedAt    int64
}

type CreateFormInput struct {
	OwnerAccountID string
	OwnerUID       int64
	Kind           string
	Title          string
	Description    string
	Questions      []FormQuestion
	MaxQuota       int64
	OnePerUser     bool
	OpensAt        int64
	ClosesAt       int64
	Now            int64
}

type PatchFormInput struct {
	FormID         string
	ActorAccountID string
	IsAdmin        bool
	Title          *string
	Description    *string
	Questions      []FormQuestion
	QuestionsSet   bool
	MaxQuota       *int64
	OpensAt        *int64
	ClosesAt       *int64
	Now            int64
}

type ListFormsQuery struct {
	Kind     string
	Status   string
	OwnerUID int64
	Page     int
	PageSize int
}

type SubmitFormInput struct {
	FormID    string
	AccountID string
	UID       int64
	Answers   map[string]any
	Now       int64
}

// --- 4. Community Relay & Parent-Child Remix Graph ---

type RemixNode struct {
	WorkKind        string
	WorkID          string
	RootKind        string
	RootID          string
	ParentKind      string
	ParentID        string
	Ancestors       []string
	Depth           int
	RemixType       string
	RelayTopic      string
	Note            string
	AuthorAccountID string
	AuthorUID       int64
	ChildCount      int64
	CreatedAt       int64
	UpdatedAt       int64
}

type CreateRemixInput struct {
	WorkKind        string
	WorkID          string
	ParentKind      string
	ParentID        string
	RemixType       string
	RelayTopic      string
	Note            string
	AuthorAccountID string
	AuthorUID       int64
	MaxRemixDepth   int
	Now             int64
}

type RemixLineage struct {
	Ancestors []RemixNode
	Node      RemixNode
	Children  []RemixNode
	HasMore   bool
}

type RemixTree struct {
	Root      RemixNode
	Nodes     []RemixNode
	Truncated bool
}

// --- Lifecycle & Export ---

type ExportBundle struct {
	Polls           []Poll
	PollVotes       []PollVote
	Debates         []Debate
	DebateStances   []DebateStance
	DebateComments  []DebateComment
	DebateDanmaku   []DebateDanmaku
	Forms           []Form
	FormSubmissions []FormSubmission
	RemixNodes      []RemixNode
}

// Store is the persistence port provided by domains.cocreate.store.
type Store interface {
	// Polls
	CreatePoll(ctx context.Context, in CreatePollInput) (Poll, error)
	ListPolls(ctx context.Context, q ListPollsQuery) ([]Poll, int64, error)
	GetPoll(ctx context.Context, pollID string) (Poll, error)
	BatchGetPolls(ctx context.Context, pollIDs []string) (map[string]Poll, error)
	GetPollVote(ctx context.Context, pollID, accountID string) (PollVote, bool, error)
	BatchGetPollVotesByAccount(ctx context.Context, pollIDs []string, accountID string) (map[string]PollVote, error)
	CastPollVote(ctx context.Context, in CastVoteInput) (Poll, PollVote, error)
	ClosePoll(ctx context.Context, pollID, actorAccountID string, isAdmin bool, now int64) (Poll, error)
	ListPollVoters(ctx context.Context, pollID string, page, pageSize int) ([]PollVote, int64, error)

	// Debates
	CreateDebate(ctx context.Context, in CreateDebateInput) (Debate, error)
	ListDebates(ctx context.Context, q ListDebatesQuery) ([]Debate, int64, error)
	GetDebate(ctx context.Context, debateID string) (Debate, error)
	BatchGetDebates(ctx context.Context, debateIDs []string) (map[string]Debate, error)
	SettleDebate(ctx context.Context, debateID, actorAccountID string, isAdmin bool, winnerStance string, now int64) (Debate, error)
	GetDebateStance(ctx context.Context, debateID, accountID string) (DebateStance, bool, error)
	PickDebateStance(ctx context.Context, in PickStanceInput) (PickStanceResult, error)
	CreateDebateComment(ctx context.Context, in CreateDebateCommentInput) (DebateComment, error)
	ListDebateComments(ctx context.Context, debateID, stance string, page, pageSize int) ([]DebateComment, int64, error)
	CreateDebateDanmaku(ctx context.Context, in CreateDebateDanmakuInput) (DebateDanmaku, error)
	ListDebateDanmaku(ctx context.Context, debateID, stance string, limit int) ([]DebateDanmaku, error)

	// Forms & Registration
	CreateForm(ctx context.Context, in CreateFormInput) (Form, error)
	ListForms(ctx context.Context, q ListFormsQuery) ([]Form, int64, error)
	GetForm(ctx context.Context, formID string) (Form, error)
	BatchGetForms(ctx context.Context, formIDs []string) (map[string]Form, error)
	PatchForm(ctx context.Context, in PatchFormInput) (Form, error)
	CloseForm(ctx context.Context, formID, actorAccountID string, isAdmin bool, now int64) (Form, error)
	SubmitForm(ctx context.Context, in SubmitFormInput) (Form, FormSubmission, error)
	GetActiveFormSubmission(ctx context.Context, formID, accountID string) (FormSubmission, bool, error)
	ListFormSubmissions(ctx context.Context, formID, status string, page, pageSize int) ([]FormSubmission, int64, error)
	ListFormSubmissionsForExport(ctx context.Context, formID string, limit int) ([]FormSubmission, error)
	CancelFormSubmission(ctx context.Context, formID, accountID string, now int64) (Form, FormSubmission, error)
	CreateFormExport(ctx context.Context, formID, ownerAccountID string, now int64) (FormExport, error)
	SetFormExportJob(ctx context.Context, exportID, jobID string, now int64) error
	GetFormExport(ctx context.Context, formID, exportID, ownerAccountID string) (FormExport, error)
	GetFormExportByID(ctx context.Context, exportID string) (FormExport, error)
	MarkFormExportRunning(ctx context.Context, exportID string, now int64) error
	CompleteFormExport(ctx context.Context, exportID, objectKey, contentType string, rowCount, sizeBytes, now int64) error
	FailFormExport(ctx context.Context, exportID, reason string, now int64) error

	// Remixes
	CreateRemix(ctx context.Context, in CreateRemixInput) (RemixNode, error)
	DeleteRemix(ctx context.Context, workKind, workID, actorAccountID string, isAdmin bool, now int64) error
	GetRemixLineage(ctx context.Context, workKind, workID string, childLimit int) (RemixLineage, error)
	GetRemixTree(ctx context.Context, workKind, workID string, maxDepth, maxNodes int) (RemixTree, error)

	// Search fallback & Account Lifecycle
	SearchLocal(ctx context.Context, kind string, q content.SearchFallbackQuery) ([]content.SearchItem, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
