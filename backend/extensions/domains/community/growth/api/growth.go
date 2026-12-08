// Package api defines the pure domain models, sentinel errors, unnamed-struct
// narrow cross-leaf ports (growth.exp@1, growth.coins@1, growth.escrow@1,
// growth.fan-medals@1), and persistence contract owned by domains.growth.
package api

import (
	"context"
	"errors"
	"strings"
)

const (
	// Supported EXP action keys for daily-capped awards.
	ExpActionLogin        = "login"
	ExpActionWatch        = "watch"
	ExpActionComment      = "comment"
	ExpActionPublish      = "publish"
	ExpActionCoin         = "coin"
	ExpActionCheckin      = "checkin"
	ExpActionCheckinRetro = "checkin_retroactive"
	ExpActionQuizPass     = "quiz_pass"
	ExpActionTaskReward   = "task_reward"
	ExpActionAdminAdjust  = "admin_adjust"

	// Quiz categories and session statuses.
	QuizCategoryFormalMember = "formal_member"
	QuizDifficultyEasy       = "easy"
	QuizDifficultyMedium     = "medium"
	QuizDifficultyHard       = "hard"
	QuizStatusInProgress     = "in_progress"
	QuizStatusSubmitted      = "submitted"
	QuizStatusExpired        = "expired"

	// Task kinds and lifetime period marker.
	TaskKindNovice     = "novice"
	TaskKindDaily      = "daily"
	TaskPeriodLifetime = "lifetime"

	// Retroactive check-in payment methods.
	RetroPayAuto  = "auto"
	RetroPayCard  = "card"
	RetroPayCoins = "coins"

	// Unified double-entry virtual coin ledger reasons.
	CoinReasonDailyActive     = "daily_active"
	CoinReasonCheckin         = "checkin"
	CoinReasonTaskReward      = "task_reward"
	CoinReasonTip             = "tip"
	CoinReasonBounty          = "bounty"
	CoinReasonRename          = "rename"
	CoinReasonRetroactiveCard = "retroactive_card"
	CoinReasonAdminGrant      = "admin_grant"
	CoinReasonContestReward   = "contest_reward"
	CoinReasonVIPMonthlyGrant = "vip_monthly_grant"

	// Coin ledger directions and system counterparty accounts.
	CoinDirectionCredit = "credit"
	CoinDirectionDebit  = "debit"
	SystemTreasuryAcct  = "system:treasury"
	SystemBurnAcct      = "system:burn"
	SystemEscrowPrefix  = "system:escrow:"

	// Coin escrow lifecycle statuses.
	EscrowStatusHeld     = "held"
	EscrowStatusSettled  = "settled"
	EscrowStatusRefunded = "refunded"

	// Heavy background job kind for annual footprint aggregation.
	JobKindGenerateAnnualReport = "growth.generate-annual-report"

	// Validation bounds.
	MinLevel              = 0
	MaxLevel              = 6
	MinFanclubLevel       = 1
	MaxFanclubLevel       = 30
	MinMedalNameRunes     = 2
	MaxMedalNameRunes     = 6
	MaxFanclubDescRunes   = 200
	MaxReasonRunes        = 200
	MaxPromptRunes        = 500
	MaxOptionRunes        = 200
	MinQuizOptions        = 2
	MaxQuizOptions        = 6
	MaxTaskTitleRunes     = 100
	MaxTaskDescRunes      = 300
	MaxSpendAmount        = 100000
	MaxAdminExpDelta      = 1000000
	MinAnnualReportYear   = 2020
	MaxAnnualReportYear   = 2100
	MaxIntimacySingleStep = 10000
)

var (
	ErrInvalidInput                = errors.New("invalid growth input")
	ErrInvalidExpAction            = errors.New("invalid exp action")
	ErrInvalidQuizCategory         = errors.New("invalid quiz category")
	ErrQuizBankEmpty               = errors.New("no active quiz questions available for category")
	ErrQuizQuestionNotFound        = errors.New("quiz question not found")
	ErrQuizSessionNotFound         = errors.New("quiz session not found")
	ErrQuizSessionExpired          = errors.New("quiz session has expired")
	ErrQuizAlreadySubmitted        = errors.New("quiz session has already been submitted")
	ErrInvalidRetroactiveDay       = errors.New("retroactive check-in day out of allowed window")
	ErrAlreadyCheckedIn            = errors.New("already checked in on target day")
	ErrInsufficientRetroactiveCard = errors.New("insufficient retroactive check-in cards")
	ErrTaskNotFound                = errors.New("task definition not found")
	ErrTaskNotCompleted            = errors.New("task target not yet completed")
	ErrTaskAlreadyClaimed          = errors.New("task reward already claimed")
	ErrInvalidCoinReason           = errors.New("invalid coin ledger reason")
	ErrInvalidCoinAmount           = errors.New("invalid coin amount")
	ErrInsufficientCoins           = errors.New("insufficient virtual coin balance")
	ErrInvalidIdempotencyKey       = errors.New("invalid idempotency key")
	ErrEscrowNotFound              = errors.New("coin escrow not found")
	ErrEscrowAlreadySettled        = errors.New("coin escrow already settled")
	ErrInvalidEscrowPayouts        = errors.New("invalid coin escrow payouts")
	ErrInvalidMedalName            = errors.New("fanclub medal name must be 2 to 6 characters")
	ErrFanclubAlreadyExists        = errors.New("creator fanclub already exists")
	ErrFanclubNotFound             = errors.New("creator fanclub not found")
	ErrFanclubInactive             = errors.New("creator fanclub is inactive")
	ErrCannotJoinOwnFanclub        = errors.New("creator cannot join own fanclub")
	ErrNotFanclubMember            = errors.New("user is not a member of this fanclub")
	ErrInvalidYear                 = errors.New("invalid annual report year")
	ErrUserNotFound                = errors.New("user not found")
	ErrStorageUnavailable          = errors.New("growth storage unavailable")
)

// ValidCoinReason reports whether r is an allowed unified double-entry coin ledger reason.
func ValidCoinReason(r string) bool {
	switch r {
	case CoinReasonDailyActive,
		CoinReasonCheckin,
		CoinReasonTaskReward,
		CoinReasonTip,
		CoinReasonBounty,
		CoinReasonRename,
		CoinReasonRetroactiveCard,
		CoinReasonAdminGrant,
		CoinReasonContestReward,
		CoinReasonVIPMonthlyGrant:
		return true
	default:
		return false
	}
}

// ValidSpendReason reports whether r is an allowed self-service coin spend reason.
func ValidSpendReason(r string) bool {
	switch r {
	case CoinReasonRename, CoinReasonBounty, CoinReasonRetroactiveCard:
		return true
	default:
		return false
	}
}

// ValidQuizDifficulty reports whether d is a valid quiz difficulty tier.
func ValidQuizDifficulty(d string) bool {
	switch d {
	case QuizDifficultyEasy, QuizDifficultyMedium, QuizDifficultyHard:
		return true
	default:
		return false
	}
}

// ValidTaskKind reports whether k is a valid task kind.
func ValidTaskKind(k string) bool {
	return k == TaskKindNovice || k == TaskKindDaily
}

// ValidCategorySlug reports whether cat is "formal_member" or a normalized partition slug.
func ValidCategorySlug(cat string) bool {
	if cat == QuizCategoryFormalMember {
		return true
	}
	if len(cat) == 0 || len(cat) > 64 {
		return false
	}
	for i, r := range cat {
		isLower := r >= 'a' && r <= 'z'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isLower && !isDigit {
			return false
		}
		if !isLower && !isDigit && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// NormalizeSlug trims and lowercases an identifier slug.
func NormalizeSlug(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// --- Narrow Cross-Leaf Exported Ports (unnamed struct aliases) ---

// ExpAwardResult is an unnamed struct alias exposed via growth.exp@1 so sibling
// leaves can award EXP without importing domains/community/growth/api.
type ExpAwardResult = struct {
	Awarded        int64
	TotalExp       int64
	Level          int
	PreviousLevel  int
	Promoted       bool
	DailyRemaining int64
	Capped         bool
}

// ExpAwarder is the narrow cross-leaf port provided as growth.exp@1.0.0.
type ExpAwarder interface {
	AwardExp(ctx context.Context, accountID, action, refID string, now int64) (ExpAwardResult, error)
}

// CoinTransferInput is an unnamed struct alias exposed via growth.coins@1 so
// sibling leaves (such as community/reactions) can mirror credits and debits
// into the unified double-entry coin ledger without cross-leaf imports.
type CoinTransferInput = struct {
	AccountID      string
	Counterparty   string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// CoinTransferResult is an unnamed struct alias returned by growth.coins@1.
type CoinTransferResult = struct {
	EntryID      string
	TxID         string
	BalanceAfter int64
	Idempotent   bool
}

// CoinBalance is an unnamed struct alias describing a user's unified virtual coin account.
type CoinBalance = struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}

// CoinLedger is the narrow cross-leaf port provided as growth.coins@1.0.0.
type CoinLedger interface {
	Credit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	Debit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	GetBalance(ctx context.Context, accountID string) (CoinBalance, error)
}

// EscrowHoldInput is an unnamed struct alias exposed via growth.escrow@1 for
// atomically locking a payer's coins into an escrow hold.
type EscrowHoldInput = struct {
	EscrowID       string
	PayerAccountID string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// EscrowPayout is an unnamed struct alias describing one recipient share in an
// escrow settlement.
type EscrowPayout = struct {
	RecipientAccountID string
	Amount             int64
}

// EscrowSettleInput is an unnamed struct alias exposed via growth.escrow@1 for
// atomically distributing a held escrow to one or more recipients.
type EscrowSettleInput = struct {
	EscrowID       string
	Payouts        []EscrowPayout
	IdempotencyKey string
	Now            int64
}

// EscrowRefundInput is an unnamed struct alias exposed via growth.escrow@1 for
// atomically returning a held escrow back to its original payer.
type EscrowRefundInput = struct {
	EscrowID       string
	IdempotencyKey string
	Now            int64
}

// EscrowRecord is an unnamed struct alias returned by growth.escrow@1 describing
// an escrow hold and its current lifecycle status.
type EscrowRecord = struct {
	Payouts              []EscrowPayout
	SettleIdempotencyKey string
	EscrowID             string
	PayerAccountID       string
	Amount               int64
	Reason               string
	RefKind              string
	RefID                string
	Status               string // "held", "settled", "refunded"
	CreatedAt            int64
	SettledAt            int64
	Idempotent           bool
}

// CoinEscrow is the narrow cross-leaf port provided as growth.escrow@1.0.0.
type CoinEscrow interface {
	ListEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]EscrowRecord, error)
	ListHeldEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]EscrowRecord, error)
	Hold(ctx context.Context, in EscrowHoldInput) (EscrowRecord, error)
	Settle(ctx context.Context, in EscrowSettleInput) (EscrowRecord, error)
	Refund(ctx context.Context, in EscrowRefundInput) (EscrowRecord, error)
	GetEscrow(ctx context.Context, escrowID string) (EscrowRecord, bool, error)
}

// EquippedFanMedal is an unnamed struct alias exposed via growth.fan-medals@1
// for site-wide medal hydration in comments, live rooms, and profile cards.
type EquippedFanMedal = struct {
	AccountID        string
	CreatorAccountID string
	CreatorUID       int64
	MedalName        string
	Level            int
	Intimacy         int64
	Active           bool
}

// FanMedalHydrator is the narrow cross-leaf port provided as growth.fan-medals@1.0.0.
type FanMedalHydrator interface {
	BatchEquippedMedals(ctx context.Context, accountIDs []string) (map[string]EquippedFanMedal, error)
}

// --- Domain Models (ZERO json/store tags) ---

// GrowthAccount captures a user's EXP, LV0-LV6 level, membership promotion,
// unlocked partitions, retroactive check-in cards, and streak summary.
type GrowthAccount struct {
	AccountID          string
	UID                int64
	TotalExp           int64
	Level              int
	NextLevelExp       int64
	ExpToNextLevel     int64
	IsFormalMember     bool
	UnlockedPartitions []string
	RetroactiveCards   int64
	CurrentStreak      int
	LongestStreak      int
	LastCheckinDay     string
	DailyEarnedToday   map[string]int64
	DailyCaps          map[string]int64
	UpdatedAt          int64
}

// ExpLedgerEntry records one immutable EXP credit or adjustment event.
type ExpLedgerEntry struct {
	EventID      string
	AccountID    string
	Action       string
	Amount       int64
	DayKey       string
	RefID        string
	BalanceAfter int64
	LevelAfter   int
	Reason       string
	CreatedAt    int64
}

// ExpLedgerQuery filters and paginates a user's EXP ledger.
type ExpLedgerQuery struct {
	AccountID string
	Action    string
	Page      int
	PageSize  int
}

// AdminAdjustExpInput describes an administrative EXP adjustment.
type AdminAdjustExpInput struct {
	TargetAccountID string
	TargetUID       int64
	Delta           int64
	Reason          string
	AdminAccountID  string
	Now             int64
}

// AdminAdjustExpOutcome summarizes the result of an administrative EXP adjustment.
type AdminAdjustExpOutcome struct {
	AccountID     string
	UID           int64
	Delta         int64
	TotalExp      int64
	PreviousLevel int
	Level         int
	EventID       string
	Reason        string
	AdjustedAt    int64
}

// PublicLevelBadge is the public level summary returned for a user profile.
type PublicLevelBadge struct {
	AccountID          string
	UID                int64
	Level              int
	TotalExp           int64
	IsFormalMember     bool
	UnlockedPartitions []string
	EquippedMedal      *EquippedFanMedal
}

// QuizQuestion represents one question in the membership/partition quiz bank.
type QuizQuestion struct {
	QuestionID   string
	Category     string
	Prompt       string
	Options      []string
	CorrectIndex int
	Difficulty   string
	Active       bool
	CreatedAt    int64
	UpdatedAt    int64
}

// CreateQuizQuestionInput defines fields for inserting a quiz bank question.
type CreateQuizQuestionInput struct {
	Category     string
	Prompt       string
	Options      []string
	CorrectIndex int
	Difficulty   string
	Active       bool
	Now          int64
}

// UpdateQuizQuestionInput defines optional patch fields for a quiz question.
type UpdateQuizQuestionInput struct {
	QuestionID   string
	Category     *string
	Prompt       *string
	Options      []string
	OptionsSet   bool
	CorrectIndex *int
	Difficulty   *string
	Active       *bool
	Now          int64
}

// ListQuizQuestionsQuery filters admin quiz bank listing.
type ListQuizQuestionsQuery struct {
	Category string
	Active   *bool
	Page     int
	PageSize int
}

// QuizSession represents one randomly assembled, time-limited quiz attempt.
type QuizSession struct {
	SessionID    string
	AccountID    string
	UID          int64
	Category     string
	QuestionIDs  []string
	Questions    []QuizQuestion
	StartedAt    int64
	ExpiresAt    int64
	SubmittedAt  int64
	Score        int
	CorrectCount int
	TotalCount   int
	PassScore    int
	Passed       bool
	Status       string
}

// QuizAnswerSubmission carries one selected option index for a question.
type QuizAnswerSubmission struct {
	QuestionID    string
	SelectedIndex int
}

// SubmitQuizInput carries a user's quiz submission payload.
type SubmitQuizInput struct {
	SessionID string
	AccountID string
	UID       int64
	Answers   []QuizAnswerSubmission
	Now       int64
}

// SubmitQuizOutcome reports grading, promotion/unlock, and EXP reward outcomes.
type SubmitQuizOutcome struct {
	Session           QuizSession
	PromotedFormal    bool
	UnlockedPartition string
	ExpAwarded        int64
	TotalExp          int64
	Level             int
}

// QuizHistoryQuery paginates a user's quiz history.
type QuizHistoryQuery struct {
	AccountID string
	Category  string
	Page      int
	PageSize  int
}

// CheckinRecord stores one daily or retroactive check-in entry.
type CheckinRecord struct {
	AccountID    string
	UID          int64
	DayKey       string
	MonthKey     string
	Retroactive  bool
	StreakAfter  int
	ExpAwarded   int64
	CoinsAwarded int64
	CreatedAt    int64
}

// CheckinOutcome reports the outcome of a daily check-in request.
type CheckinOutcome struct {
	DayKey           string
	AlreadyCheckedIn bool
	CurrentStreak    int
	LongestStreak    int
	ExpAwarded       int64
	MilestoneExp     int64
	CoinsAwarded     int64
	MilestoneCoins   int64
	TotalExp         int64
	Level            int
	CoinBalance      int64
}

// RetroactiveCheckinInput requests a make-up check-in for a missed day.
type RetroactiveCheckinInput struct {
	AccountID     string
	UID           int64
	DayKey        string
	PaymentMethod string
	Now           int64
}

// RetroactiveCheckinOutcome reports a repaired check-in and updated streak.
type RetroactiveCheckinOutcome struct {
	DayKey           string
	PaidWith         string
	CoinsSpent       int64
	RetroactiveCards int64
	CurrentStreak    int
	LongestStreak    int
	ExpAwarded       int64
	TotalExp         int64
	Level            int
	CoinBalance      int64
}

// CheckinCalendar aggregates one UTC month of check-ins and streak metrics.
type CheckinCalendar struct {
	Month            string
	Records          []CheckinRecord
	CurrentStreak    int
	LongestStreak    int
	RetroactiveCards int64
	CheckedInToday   bool
}

// TaskDef defines one novice or daily task in the task center.
type TaskDef struct {
	TaskID      string
	Kind        string
	Title       string
	Description string
	ActionKey   string
	TargetCount int64
	ExpReward   int64
	CoinReward  int64
	Active      bool
	CreatedAt   int64
	UpdatedAt   int64
}

// CreateTaskDefInput defines fields for creating a task definition.
type CreateTaskDefInput struct {
	TaskID      string
	Kind        string
	Title       string
	Description string
	ActionKey   string
	TargetCount int64
	ExpReward   int64
	CoinReward  int64
	Active      bool
	Now         int64
}

// UpdateTaskDefInput defines optional patch fields for a task definition.
type UpdateTaskDefInput struct {
	TaskID      string
	Title       *string
	Description *string
	ActionKey   *string
	TargetCount *int64
	ExpReward   *int64
	CoinReward  *int64
	Active      *bool
	Now         int64
}

// TaskProgressView merges a task definition with the user's progress for the active period.
type TaskProgressView struct {
	Task        TaskDef
	PeriodKey   string
	Progress    int64
	Completed   bool
	CompletedAt int64
	Claimed     bool
	ClaimedAt   int64
}

// RecordTaskProgressInput advances task progress for an action key or explicit task ID.
type RecordTaskProgressInput struct {
	AccountID string
	ActionKey string
	TaskID    string
	Delta     int64
	Now       int64
}

// ClaimTaskOutcome reports atomic settlement of a completed task's rewards.
type ClaimTaskOutcome struct {
	TaskID       string
	PeriodKey    string
	ExpAwarded   int64
	CoinsAwarded int64
	TotalExp     int64
	Level        int
	CoinBalance  int64
}

// CoinJournalEntry is one immutable double-entry coin journal row.
type CoinJournalEntry struct {
	EntryID        string
	TxID           string
	DebitAccount   string
	CreditAccount  string
	AccountID      string
	Direction      string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	BalanceAfter   int64
	IdempotencyKey string
	CreatedAt      int64
}

// CoinLedgerQuery filters and paginates a user's coin journal.
type CoinLedgerQuery struct {
	AccountID string
	Reason    string
	Page      int
	PageSize  int
}

// SpendCoinsInput specifies a self-service atomic coin spend.
type SpendCoinsInput struct {
	AccountID      string
	UID            int64
	Reason         string
	Amount         int64
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// SpendCoinsOutcome reports the settled debit and optional side effect (e.g. retroactive card count).
type SpendCoinsOutcome struct {
	EntryID          string
	TxID             string
	Amount           int64
	Reason           string
	BalanceAfter     int64
	Idempotent       bool
	RetroactiveCards int64
}

// Fanclub describes a creator's exclusive fanclub and medal metadata.
type Fanclub struct {
	CreatorAccountID string
	CreatorUID       int64
	MedalName        string
	Description      string
	MemberCount      int64
	Active           bool
	CreatedAt        int64
	UpdatedAt        int64
}

// FanclubMember captures one fan's membership, intimacy, level (1..30), and equipped medal flag.
type FanclubMember struct {
	CreatorAccountID string
	CreatorUID       int64
	MemberAccountID  string
	MemberUID        int64
	MedalName        string
	Intimacy         int64
	DailyIntimacy    int64
	LastIntimacyDay  string
	Level            int
	Equipped         bool
	Active           bool
	JoinedAt         int64
	UpdatedAt        int64
}

// CreateFanclubInput creates a creator's fanclub.
type CreateFanclubInput struct {
	CreatorAccountID string
	CreatorUID       int64
	MedalName        string
	Description      string
	Now              int64
}

// UpdateFanclubInput updates a creator's fanclub metadata or active flag.
type UpdateFanclubInput struct {
	CreatorAccountID string
	MedalName        *string
	Description      *string
	Active           *bool
	Now              int64
}

// RecordIntimacyInput records interaction intimacy in a creator's fanclub.
type RecordIntimacyInput struct {
	CreatorAccountID string
	MemberAccountID  string
	Amount           int64
	Source           string
	Now              int64
}

// RecordIntimacyOutcome summarizes capped intimacy accrual, decay, and level up.
type RecordIntimacyOutcome struct {
	CreatorAccountID string
	CreatorUID       int64
	MedalName        string
	Intimacy         int64
	Added            int64
	Decayed          int64
	DailyIntimacy    int64
	DailyCap         int64
	DailyRemaining   int64
	Capped           bool
	Level            int
	PreviousLevel    int
	LeveledUp        bool
}

// AnnualReport is an immutable yearly community footprint snapshot for one account.
type AnnualReport struct {
	AccountID      string
	UID            int64
	Year           int
	TotalExpEarned int64
	LevelReached   int
	CheckinDays    int
	LongestStreak  int
	CoinsEarned    int64
	CoinsSpent     int64
	FanclubsJoined int
	QuizzesPassed  int
	TopTags        []string
	Highlights     []string
	GeneratedAt    int64
}

// ExportBundle carries all personal growth records for dataexport.sources@1.
type ExportBundle struct {
	Account       *GrowthAccount
	ExpLedger     []ExpLedgerEntry
	QuizSessions  []QuizSession
	Checkins      []CheckinRecord
	TaskProgress  []TaskProgressView
	CoinBalance   *CoinBalance
	CoinJournal   []CoinJournalEntry
	OwnedFanclub  *Fanclub
	JoinedClubs   []FanclubMember
	AnnualReports []AnnualReport
}

// Store is the persistence and business contract provided as growth.store@1.0.0.
type Store interface {
	ExpAwarder
	CoinLedger
	CoinEscrow
	FanMedalHydrator

	// EXP & Leveling
	GetAccount(ctx context.Context, accountID string, uid int64, now int64) (GrowthAccount, error)
	GetAccountLevel(ctx context.Context, accountID string) (int, error)
	GetPublicLevel(ctx context.Context, accountID string, uid int64, now int64) (PublicLevelBadge, error)
	ListExpLedger(ctx context.Context, q ExpLedgerQuery) ([]ExpLedgerEntry, int64, error)
	AdminAdjustExp(ctx context.Context, in AdminAdjustExpInput) (AdminAdjustExpOutcome, error)

	// Membership & Partition Quizzes
	CreateQuizSession(ctx context.Context, accountID string, uid int64, category string, now int64) (QuizSession, error)
	SubmitQuizSession(ctx context.Context, in SubmitQuizInput) (SubmitQuizOutcome, error)
	ListQuizHistory(ctx context.Context, q QuizHistoryQuery) ([]QuizSession, int64, error)
	ListQuizQuestions(ctx context.Context, q ListQuizQuestionsQuery) ([]QuizQuestion, int64, error)
	CreateQuizQuestion(ctx context.Context, in CreateQuizQuestionInput) (QuizQuestion, error)
	UpdateQuizQuestion(ctx context.Context, in UpdateQuizQuestionInput) (QuizQuestion, error)
	DeleteQuizQuestion(ctx context.Context, questionID string) error

	// Daily Check-in, Streak, Retroactive Make-Up & Tasks
	CheckIn(ctx context.Context, accountID string, uid int64, now int64) (CheckinOutcome, error)
	RetroactiveCheckIn(ctx context.Context, in RetroactiveCheckinInput) (RetroactiveCheckinOutcome, error)
	GetCheckinCalendar(ctx context.Context, accountID string, month string, now int64) (CheckinCalendar, error)
	ListMyTasks(ctx context.Context, accountID string, kind string, now int64) ([]TaskProgressView, error)
	RecordTaskProgress(ctx context.Context, in RecordTaskProgressInput) ([]TaskProgressView, error)
	ClaimTaskReward(ctx context.Context, accountID string, uid int64, taskID string, now int64) (ClaimTaskOutcome, error)
	ListTaskDefs(ctx context.Context, kind string, activeOnly bool) ([]TaskDef, error)
	CreateTaskDef(ctx context.Context, in CreateTaskDefInput) (TaskDef, error)
	UpdateTaskDef(ctx context.Context, in UpdateTaskDefInput) (TaskDef, error)
	DeleteTaskDef(ctx context.Context, taskID string) error

	// Unified Double-Entry Coin Ledger
	ListCoinLedger(ctx context.Context, q CoinLedgerQuery) (CoinBalance, []CoinJournalEntry, int64, error)
	SpendCoins(ctx context.Context, in SpendCoinsInput) (SpendCoinsOutcome, error)

	// Creator Fanclubs & Medals
	CreateFanclub(ctx context.Context, in CreateFanclubInput) (Fanclub, error)
	UpdateFanclub(ctx context.Context, in UpdateFanclubInput) (Fanclub, error)
	GetFanclubByCreator(ctx context.Context, creatorAccountID string, viewerAccountID string, now int64) (Fanclub, *FanclubMember, error)
	JoinFanclub(ctx context.Context, creatorAccountID string, memberAccountID string, memberUID int64, now int64) (FanclubMember, bool, error)
	LeaveFanclub(ctx context.Context, creatorAccountID string, memberAccountID string, now int64) error
	RecordIntimacy(ctx context.Context, in RecordIntimacyInput) (RecordIntimacyOutcome, error)
	ListMyFanclubs(ctx context.Context, memberAccountID string, now int64) ([]FanclubMember, error)
	EquipFanMedal(ctx context.Context, memberAccountID string, creatorAccountID string, now int64) (FanclubMember, error)

	// Personal Annual Footprint Report
	GetOrGenerateAnnualReport(ctx context.Context, accountID string, uid int64, year int, now int64) (AnnualReport, error)
	GenerateAnnualReportSnapshot(ctx context.Context, accountID string, uid int64, year int, now int64) (AnnualReport, bool, error)
	ListAnnualReportCandidateAccounts(ctx context.Context, afterAccountID string, limit int) ([]struct {
		AccountID string
		UID       int64
	}, error)

	// Lifecycle (Export & Cleanup)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
