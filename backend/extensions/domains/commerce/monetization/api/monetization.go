package api

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/billing"
)

const (
	// Payment order and charge statuses.
	OrderStatusPending        = "pending"
	OrderStatusSettled        = "settled"
	OrderStatusFailed         = "failed"
	OrderStatusRefunded       = "refunded"
	OrderStatusRefundDisputed = "refund_disputed"

	// Admin resolution actions for disputed settled-order refunds.
	RefundDisputeActionComplete = "complete_refund"
	RefundDisputeActionDismiss  = "dismiss"

	// Payment settlement modes.
	PayModeWallet      = "wallet"
	PayModeCallback    = "callback"
	PayModeAdminCredit = "admin_credit"
	PayModeAdminDebit  = "admin_debit"
	PayModeIncentive   = "incentive"

	// Escrow statuses.
	EscrowStatusHeld              = "held"
	EscrowStatusPartiallyReleased = "partially_released"
	EscrowStatusReleased          = "released"
	EscrowStatusRefunded          = "refunded"

	// Sponsorship statuses.
	SponsorshipStatusActive      = "active"
	SponsorshipStatusGracePeriod = "grace_period"
	SponsorshipStatusExpired     = "expired"
	SponsorshipStatusCanceled    = "canceled"

	// Split agreement statuses.
	SplitStatusPendingAcceptance = "pending_acceptance"
	SplitStatusActive            = "active"
	SplitStatusSuperseded        = "superseded"
	SplitStatusRejected          = "rejected"

	// Incentive run statuses.
	IncentiveRunRunning   = "running"
	IncentiveRunCompleted = "completed"
	IncentiveRunFailed    = "failed"
	IncentiveRunPreview   = "preview"

	// Thank-you board scopes and periods.
	ThankYouScopeCreator  = "creator"
	ThankYouScopeWork     = "work"
	ThankYouPeriodMonthly = "monthly"
	ThankYouPeriodAllTime = "all_time"
	ThankYouAllKey        = "all"

	// Settlement categories.
	CategoryAdminTopup       = "admin_topup"
	CategoryAdminDebit       = "admin_debit"
	CategoryTipCharge        = "tip_charge"
	CategorySponsorship      = "sponsorship"
	CategoryCreatorIncentive = "creator_incentive"
	CategoryRefundReversal   = "refund_reversal"

	// System double-entry counterparties.
	SystemAccountTopup           = "system:topup"
	SystemAccountGateway         = "system:gateway"
	SystemAccountPlatformFee     = "system:platform_fee"
	SystemAccountPlatformRevenue = "system:platform_revenue"
	SystemAccountIncentivePool   = "system:incentive_pool"
	SystemEscrowPrefix           = "system:escrow:"

	// Telemetry ingest modes.
	TelemetryModeReplace   = "replace"
	TelemetryModeIncrement = "increment"

	// Heavy worker identifiers.
	JobKindSponsorshipSweep       = "monetization.sponsorship-sweep"
	JobKindIncentiveSettlement    = "monetization.incentive-settlement"
	ScheduleIDSponsorshipSweep    = "monetization.sponsorship-sweep-schedule"
	ScheduleIDIncentiveSettlement = "monetization.incentive-settlement-schedule"
)

var (
	ErrStorageUnavailable    = errors.New("monetization: storage unavailable")
	ErrFeatureDisabled       = errors.New("monetization: feature disabled")
	ErrInvalidInput          = errors.New("monetization: invalid input")
	ErrInvalidAmount         = errors.New("monetization: invalid monetary amount")
	ErrInvalidCurrency       = errors.New("monetization: invalid currency code")
	ErrInvalidIdempotencyKey = errors.New("monetization: invalid idempotency key")
	ErrIdempotencyConflict   = errors.New("monetization: idempotency key conflict")
	ErrInsufficientFunds     = errors.New("monetization: insufficient wallet balance")
	ErrOrderNotFound         = errors.New("monetization: payment order not found")
	ErrInvalidOrderState     = errors.New("monetization: invalid payment order state")
	ErrAmountMismatch        = errors.New("monetization: callback amount or currency mismatch")
	ErrEscrowNotFound        = errors.New("monetization: escrow not found")
	ErrInvalidEscrowState    = errors.New("monetization: invalid escrow state")
	ErrChargeOutOfRange      = errors.New("monetization: charge amount out of configured bounds")
	ErrCannotTipSelf         = errors.New("monetization: cannot tip own account")
	ErrForbidden             = errors.New("monetization: operation forbidden")
	ErrTierNotFound          = errors.New("monetization: sponsorship tier not found")
	ErrTierLimitReached      = errors.New("monetization: maximum sponsorship tiers reached")
	ErrTierRankConflict      = errors.New("monetization: sponsorship tier rank already in use")
	ErrTierInactive          = errors.New("monetization: sponsorship tier is inactive")
	ErrTierHasSubscribers    = errors.New("monetization: sponsorship tier still has active subscribers")
	ErrCannotSponsorSelf     = errors.New("monetization: cannot sponsor own account")
	ErrSponsorshipNotFound   = errors.New("monetization: sponsorship not found")
	ErrInvalidPeriodKey      = errors.New("monetization: invalid period key")
	ErrInvalidSplitRules     = errors.New("monetization: invalid co-creator split rules")
	ErrInvalidSplitParty     = errors.New("monetization: split participant not authorized on work")
	ErrWorkNotFound          = errors.New("monetization: referenced work not found")
	ErrSplitNotFound         = errors.New("monetization: split agreement not found")
	ErrInvalidSplitState     = errors.New("monetization: invalid split agreement state")
	ErrInvalidCallbackSig    = errors.New("monetization: invalid payment callback signature")
	ErrCallbackUnavailable   = errors.New("monetization: payment callback verification unavailable")
)

// NormalizeWorkKind canonicalizes supported work kinds.
func NormalizeWorkKind(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidWorkKind checks whether a non-empty work kind is supported.
func ValidWorkKind(kind string) bool {
	switch NormalizeWorkKind(kind) {
	case "video", "moment", "article", "visual_work", "audio", "course":
		return true
	default:
		return false
	}
}

// Wallet summarizes an account's prepaid buyer funds, escrowed funds, and settled creator earnings.
type Wallet struct {
	AccountID                string
	Currency                 string
	BalanceCents             int64
	FrozenCents              int64
	EarningsAvailableCents   int64
	DisputedRefundCount      int64
	DisputedEarningsCents    int64
	EarningsWithdrawalFrozen bool
	TotalCreditedCents       int64
	TotalDebitedCents        int64
	Version                  int64
	CreatedAt                int64
	UpdatedAt                int64
}

// LedgerEntry is one append-only double-entry commerce journal row.
type LedgerEntry struct {
	EntryID       string
	TxID          string
	DebitAccount  string
	CreditAccount string
	AmountCents   int64
	Currency      string
	Category      string
	OrderID       string
	WorkKind      string
	WorkID        string
	CreatedAt     int64
}

// WalletLedgerQuery filters paginated wallet ledger lookups.
type WalletLedgerQuery struct {
	AccountID string
	Currency  string
	Category  string
	Page      int
	PageSize  int
}

// AdminCreditInput requests an idempotent admin/sandbox wallet top-up.
type AdminCreditInput struct {
	TargetAccountID string
	AmountCents     int64
	Currency        string
	Reason          string
	IdempotencyKey  string
	AdminAccountID  string
	Now             int64
}

// AdminCreditOutcome summarizes one completed or replayed wallet top-up.
type AdminCreditOutcome struct {
	TxID         string
	OrderID      string
	AccountID    string
	Currency     string
	AmountCents  int64
	BalanceAfter int64
	Idempotent   bool
	CreatedAt    int64
}

// AdminDebitInput requests an idempotent admin wallet reversal / clawback with mandatory reference and reason.
type AdminDebitInput struct {
	TargetAccountID  string
	ReferenceOrderID string
	AmountCents      int64
	Currency         string
	Reason           string
	IdempotencyKey   string
	AdminAccountID   string
	Now              int64
}

// AdminDebitOutcome summarizes one completed or replayed admin wallet debit reversal.
type AdminDebitOutcome struct {
	TxID             string
	OrderID          string
	ReferenceOrderID string
	AccountID        string
	Currency         string
	AmountCents      int64
	BalanceAfter     int64
	Idempotent       bool
	CreatedAt        int64
}

// AdminLedgerQuery filters global double-entry ledger inspection.
type AdminLedgerQuery struct {
	AccountID string
	Currency  string
	Category  string
	OrderID   string
	TxID      string
	Page      int
	PageSize  int
}

// AdminOrderQuery filters global payment order inspection.
type AdminOrderQuery struct {
	AccountID string
	Status    string
	Category  string
	PayMode   string
	OrderID   string
	Page      int
	PageSize  int
}

// PaymentOrder summarizes a persisted commerce payment or adjustment order for admin inspection.
type PaymentOrder struct {
	OrderID            string
	TxID               string
	BuyerAccountID     string
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	Category           string
	PayMode            string
	Status             string
	GrossCents         int64
	PlatformFeeCents   int64
	NetCents           int64
	Currency           string
	SplitApplied       bool
	Provider           string
	ProviderTxID       string
	DisputeReason      string
	BuyerBalanceAfter  int64
	CreatedAt          int64
	SettledAt          int64
	UpdatedAt          int64
}

// EscrowRecord describes a commerce escrow hold and its cumulative releases/refunds.
type EscrowRecord struct {
	EscrowID       string
	PayerAccountID string
	Category       string
	RefID          string
	Currency       string
	Status         string
	HeldCents      int64
	ReleasedCents  int64
	RefundedCents  int64
	CreatedAt      int64
	UpdatedAt      int64
}

// CallbackOutcome summarizes processing an authenticated payment webhook callback.
type CallbackOutcome struct {
	OrderID          string
	TxID             string
	EventID          string
	Status           string
	GrossCents       int64
	PlatformFeeCents int64
	NetCents         int64
	Currency         string
	SplitApplied     bool
	Idempotent       bool
	SettledAt        int64
}

// RefundDisputeOrder represents a settled payment order held in manual_review pending admin action.
type RefundDisputeOrder struct {
	OrderID            string
	TxID               string
	BuyerAccountID     string
	RecipientAccountID string
	Category           string
	WorkKind           string
	WorkID             string
	Status             string
	GrossCents         int64
	PlatformFeeCents   int64
	NetCents           int64
	Currency           string
	SplitApplied       bool
	RefundEventID      string
	RefundProvider     string
	RefundProviderTxID string
	DisputeReason      string
	SettledAt          int64
	UpdatedAt          int64
}

// ResolveRefundDisputeInput carries admin resolution parameters for a disputed refund order.
type ResolveRefundDisputeInput struct {
	OrderID        string
	Action         string // "complete_refund" | "dismiss"
	Reason         string
	AdminAccountID string
	Now            int64
}

// Charge represents one single tip / charging order.
type Charge struct {
	OrderID            string
	BuyerAccountID     string
	BuyerUID           int64
	RecipientAccountID string
	RecipientUID       int64
	WorkKind           string
	WorkID             string
	AmountCents        int64
	PlatformFeeCents   int64
	NetCents           int64
	Currency           string
	PayMode            string
	Status             string
	Anonymous          bool
	Message            string
	TxID               string
	SplitApplied       bool
	IdempotencyKey     string
	MonthKey           string
	CreatedAt          int64
	SettledAt          int64
	UpdatedAt          int64
}

// CreateChargeInput carries parameters for creating a tip / charging order.
type CreateChargeInput struct {
	BuyerAccountID     string
	BuyerUID           int64
	RecipientAccountID string
	RecipientUID       int64
	WorkKind           string
	WorkID             string
	AmountCents        int64
	Currency           string
	PayMode            string
	Anonymous          bool
	Message            string
	IdempotencyKey     string
	Now                int64
}

// CreateChargeOutcome returns the persisted charge and optional checkout intent.
type CreateChargeOutcome struct {
	Charge            Charge
	BuyerBalanceAfter int64
	Idempotent        bool
	PaymentIntent     *billing.PaymentIntent
}

// ThankYouEntry is one ranked row on a creator or work thank-you leaderboard.
type ThankYouEntry struct {
	Rank               int
	Scope              string
	CreatorAccountID   string
	WorkKind           string
	WorkID             string
	PeriodKey          string
	SupporterAccountID string
	SupporterUID       int64
	Anonymous          bool
	TotalCents         int64
	ChargeCount        int64
	LastMessage        string
	LastChargedAt      int64
}

// ThankYouQuery selects a monthly or all-time thank-you leaderboard slice.
type ThankYouQuery struct {
	Scope            string // "creator" | "work"
	CreatorAccountID string
	WorkKind         string
	WorkID           string
	Period           string // "monthly" | "all_time"
	MonthKey         string // "YYYY-MM" when Period == "monthly"
	Limit            int
}

// SponsorshipTier defines one creator-configured monthly membership tier.
type SponsorshipTier struct {
	TierID                string
	CreatorAccountID      string
	CreatorUID            int64
	Name                  string
	Description           string
	PriceCents            int64
	Currency              string
	Rank                  int
	AllowOriginalDownload bool
	Perks                 []string
	Active                bool
	CreatedAt             int64
	UpdatedAt             int64
}

// CreateTierInput defines creation inputs for a creator sponsorship tier.
type CreateTierInput struct {
	CreatorAccountID      string
	CreatorUID            int64
	Name                  string
	Description           string
	PriceCents            int64
	Currency              string
	Rank                  int
	AllowOriginalDownload bool
	Perks                 []string
	Active                *bool
	Now                   int64
}

// UpdateTierInput defines partial updates for an existing sponsorship tier.
type UpdateTierInput struct {
	TierID                string
	CreatorAccountID      string
	Name                  *string
	Description           *string
	PriceCents            *int64
	Rank                  *int
	AllowOriginalDownload *bool
	Perks                 *[]string
	Active                *bool
	Now                   int64
}

// Sponsorship represents one subscriber's active or historical monthly tier membership for a creator.
type Sponsorship struct {
	SponsorshipID         string
	SubscriberAccountID   string
	SubscriberUID         int64
	CreatorAccountID      string
	CreatorUID            int64
	TierID                string
	TierName              string
	TierRank              int
	PriceCents            int64
	Currency              string
	AllowOriginalDownload bool
	Status                string
	AutoRenew             bool
	CurrentPeriodStart    int64
	CurrentPeriodEnd      int64
	GraceEndsAt           int64
	CanceledAt            int64
	LastOrderID           string
	RenewalCount          int
	CreatedAt             int64
	UpdatedAt             int64
}

// SubscribeInput subscribes or upgrades a user to a creator's sponsorship tier.
type SubscribeInput struct {
	SubscriberAccountID string
	SubscriberUID       int64
	CreatorAccountID    string
	CreatorUID          int64
	TierID              string
	AutoRenew           bool
	IdempotencyKey      string
	Now                 int64
}

// SponsorshipOutcome pairs the updated sponsorship with its settlement metadata.
type SponsorshipOutcome struct {
	Sponsorship       Sponsorship
	TxID              string
	OrderID           string
	GrossCents        int64
	PlatformFeeCents  int64
	NetCents          int64
	BuyerBalanceAfter int64
	Idempotent        bool
}

// SponsorshipListQuery filters subscriber or creator sponsorship listings.
type SponsorshipListQuery struct {
	AccountID string
	Status    string
	TierID    string
	Page      int
	PageSize  int
}

// SponsorshipSweepSummary summarizes one periodic sponsorship expiration/auto-renewal sweep.
type SponsorshipSweepSummary struct {
	AutoRenewed  int
	MovedToGrace int
	Expired      int
	Failed       int
}

// WorkTelemetryItem carries period-scoped work performance metrics for incentive calculation.
type WorkTelemetryItem struct {
	PeriodKey                  string
	WorkKind                   string
	WorkID                     string
	CreatorAccountID           string
	EffectiveCompletionSeconds float64
	WeightedInteractions       float64
	WindowStart                int64
	WindowEnd                  int64
	UpdatedAt                  int64
}

// IncentiveWorkLine records one work's score, anti-fraud adjustment, and creator payout share.
type IncentiveWorkLine struct {
	WorkKind          string
	WorkID            string
	RawScore          float64
	FraudFactor       float64
	AdjustedScore     float64
	GrossWorkCents    int64
	CreatorShareCents int64
	SplitApplied      bool
	Role              string
}

// IncentiveRun records one periodic traffic-sharing incentive settlement batch.
type IncentiveRun struct {
	RunID               string
	PeriodKey           string
	PoolBudgetCents     int64
	Currency            string
	DistributedCents    int64
	TotalQualityScore   float64
	EligibleWorkCount   int
	ExcludedWorkCount   int
	SettledCreatorCount int
	Status              string
	TriggeredBy         string
	Idempotent          bool
	StartedAt           int64
	CompletedAt         int64
}

// IncentiveStatement is one immutable per-period payout statement for a creator.
type IncentiveStatement struct {
	StatementID        string
	RunID              string
	PeriodKey          string
	CreatorAccountID   string
	Currency           string
	TotalPayoutCents   int64
	TotalAdjustedScore float64
	WorkBreakdown      []IncentiveWorkLine
	TxIDs              []string
	SettledAt          int64
	CreatedAt          int64
}

// SplitRuleWithAcceptance pairs a co-creator share in basis points with acceptance status.
type SplitRuleWithAcceptance struct {
	AccountID  string
	UID        int64
	Role       string
	ShareBps   int
	Accepted   bool
	AcceptedAt int64
}

// SplitAgreement governs co-authored work revenue distribution once all participants accept.
type SplitAgreement struct {
	AgreementID       string
	WorkKind          string
	WorkID            string
	ProposerAccountID string
	Status            string
	Rules             []SplitRuleWithAcceptance
	CreatedAt         int64
	UpdatedAt         int64
	ActivatedAt       int64
}

// ProposeSplitInput proposes a new multi-creator revenue split for a work.
type ProposeSplitInput struct {
	WorkKind          string
	WorkID            string
	ProposerAccountID string
	Rules             []SplitRuleWithAcceptance
	Now               int64
}

// WorkSplitView returns the current active and/or pending split agreement for a work.
type WorkSplitView struct {
	WorkKind string
	WorkID   string
	Active   *SplitAgreement
	Pending  *SplitAgreement
	Latest   *SplitAgreement
}

// SplitLedgerEntry records one per-transaction co-creator split payout.
type SplitLedgerEntry struct {
	SplitEntryID       string
	TxID               string
	OrderID            string
	AgreementID        string
	WorkKind           string
	WorkID             string
	Category           string
	RecipientAccountID string
	Role               string
	ShareBps           int
	GrossNetCents      int64
	AmountCents        int64
	Currency           string
	CreatedAt          int64
}

// SplitLedgerQuery filters a creator's co-authored split payout ledger.
type SplitLedgerQuery struct {
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	Category           string
	Page               int
	PageSize           int
}

// DayRevenueMetrics summarizes settled monetization revenue for one UTC day (for analytics.collectors@1).
type DayRevenueMetrics struct {
	GrossCents         int64
	PlatformFeeCents   int64
	ActiveSponsorships int64
}

// ExportBundle holds all personal monetization records for GDPR/data export.
type ExportBundle struct {
	Wallets             []Wallet
	LedgerEntries       []LedgerEntry
	Charges             []Charge
	SponsorshipTiers    []SponsorshipTier
	Sponsorships        []Sponsorship
	IncentiveStatements []IncentiveStatement
	SplitAgreements     []SplitAgreement
	SplitLedger         []SplitLedgerEntry
}

// Store is the complete persistence and domain execution capability ("monetization.store@1.0.0").
type Store interface {
	SettlementPort

	// Wallet & admin/callback settlement.
	GetWalletAndLedger(ctx context.Context, q WalletLedgerQuery) (Wallet, []LedgerEntry, int64, error)
	AdminCreditWallet(ctx context.Context, in AdminCreditInput) (AdminCreditOutcome, error)
	AdminDebitWallet(ctx context.Context, in AdminDebitInput) (AdminDebitOutcome, error)
	AdminListLedger(ctx context.Context, q AdminLedgerQuery) ([]LedgerEntry, int64, error)
	AdminListOrders(ctx context.Context, q AdminOrderQuery) ([]PaymentOrder, int64, error)
	GetEscrow(ctx context.Context, escrowID string) (EscrowRecord, bool, error)
	ProcessPaymentCallback(ctx context.Context, ver billing.CallbackVerification, now int64) (CallbackOutcome, error)
	ListRefundDisputes(ctx context.Context, page, pageSize int) ([]RefundDisputeOrder, int64, error)
	ResolveRefundDispute(ctx context.Context, in ResolveRefundDisputeInput) (CallbackOutcome, error)

	// §14.1 Item 1: Single tips / charging & thank-you leaderboards.
	CreateCharge(ctx context.Context, in CreateChargeInput, checkout billing.CheckoutProvider) (CreateChargeOutcome, error)
	GetCharge(ctx context.Context, orderID string) (Charge, bool, error)
	GetThankYouBoard(ctx context.Context, q ThankYouQuery) ([]ThankYouEntry, error)

	// §14.1 Item 2: Creator monthly tiered sponsorships & access guard support.
	CreateSponsorshipTier(ctx context.Context, in CreateTierInput) (SponsorshipTier, error)
	ListCreatorTiers(ctx context.Context, creatorAccountID string, activeOnly bool) ([]SponsorshipTier, error)
	GetSponsorshipTier(ctx context.Context, tierID string) (SponsorshipTier, bool, error)
	UpdateSponsorshipTier(ctx context.Context, in UpdateTierInput) (SponsorshipTier, error)
	DeleteSponsorshipTier(ctx context.Context, creatorAccountID, tierID string) error
	SubscribeSponsorship(ctx context.Context, in SubscribeInput) (SponsorshipOutcome, error)
	CancelSponsorship(ctx context.Context, subscriberAccountID, sponsorshipID string, now int64) (Sponsorship, error)
	RenewSponsorship(ctx context.Context, subscriberAccountID, sponsorshipID, idempotencyKey string, now int64) (SponsorshipOutcome, error)
	ListMySponsorships(ctx context.Context, q SponsorshipListQuery) ([]Sponsorship, int64, error)
	ListCreatorSubscribers(ctx context.Context, q SponsorshipListQuery) ([]Sponsorship, int64, error)
	GetActiveSponsorshipForAccess(ctx context.Context, subscriberAccountID, creatorAccountID string, now int64) (Sponsorship, bool, error)
	SweepExpiringSponsorships(ctx context.Context, now int64) (SponsorshipSweepSummary, error)

	// §14.1 Item 3: Platform traffic-sharing creator incentive periodic settlement.
	UpsertWorkTelemetry(ctx context.Context, periodKey, mode string, items []WorkTelemetryItem, now int64) (int, error)
	RunIncentiveSettlement(ctx context.Context, periodKey, triggeredBy string, now int64) (IncentiveRun, error)
	PreviewIncentiveSettlement(ctx context.Context, periodKey, triggeredBy string, now int64) (IncentiveRun, []IncentiveStatement, error)
	ListIncentiveRuns(ctx context.Context, page, pageSize int) ([]IncentiveRun, int64, error)
	ListRunIncentiveStatements(ctx context.Context, runOrPeriod string, page, pageSize int) ([]IncentiveStatement, int64, error)
	ListCreatorIncentiveStatements(ctx context.Context, creatorAccountID string, page, pageSize int) ([]IncentiveStatement, int64, error)

	// §14.1 Item 4: Multi-creator co-authored work split ledger.
	ProposeSplitAgreement(ctx context.Context, in ProposeSplitInput) (SplitAgreement, error)
	GetWorkSplitAgreement(ctx context.Context, workKind, workID string) (WorkSplitView, error)
	RespondSplitAgreement(ctx context.Context, agreementID, actorAccountID string, accept bool, now int64) (SplitAgreement, error)
	ListAccountSplitAgreements(ctx context.Context, accountID, status string, page, pageSize int) ([]SplitAgreement, int64, error)
	ListCreatorSplitLedger(ctx context.Context, q SplitLedgerQuery) ([]SplitLedgerEntry, int64, error)

	// Analytics, export, and account cleanup hooks.
	CollectDayRevenueMetrics(ctx context.Context, dayKey string) (DayRevenueMetrics, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string, now int64) error
}
