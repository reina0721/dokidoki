package httpapi

// WalletData is the wire representation of an account's prepaid and creator earnings wallet.
type WalletData struct {
	AccountID                string `json:"accountId"`
	Currency                 string `json:"currency"`
	BalanceCents             int64  `json:"balanceCents"`
	FrozenCents              int64  `json:"frozenCents"`
	EarningsAvailableCents   int64  `json:"earningsAvailableCents"`
	DisputedRefundCount      int64  `json:"disputedRefundCount,omitempty"`
	DisputedEarningsCents    int64  `json:"disputedEarningsCents,omitempty"`
	EarningsWithdrawalFrozen bool   `json:"earningsWithdrawalFrozen"`
	TotalCreditedCents       int64  `json:"totalCreditedCents"`
	TotalDebitedCents        int64  `json:"totalDebitedCents"`
	Version                  int64  `json:"version"`
	UpdatedAt                int64  `json:"updatedAt"`
}

// LedgerEntryData is one immutable double-entry commerce journal row.
type LedgerEntryData struct {
	EntryID       string `json:"entryId"`
	TxID          string `json:"txId"`
	DebitAccount  string `json:"debitAccount"`
	CreditAccount string `json:"creditAccount"`
	AmountCents   int64  `json:"amountCents"`
	Currency      string `json:"currency"`
	Category      string `json:"category"`
	OrderID       string `json:"orderId,omitempty"`
	WorkKind      string `json:"workKind,omitempty"`
	WorkID        string `json:"workId,omitempty"`
	CreatedAt     int64  `json:"createdAt"`
}

// WalletPageData pairs a user's wallet summary with recent ledger entries.
type WalletPageData struct {
	Wallet  WalletData        `json:"wallet"`
	Entries []LedgerEntryData `json:"entries"`
}

// AdminCreditWalletRequest is the admin top-up request body.
type AdminCreditWalletRequest struct {
	AmountCents    int64  `json:"amountCents"`
	Currency       string `json:"currency"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// UserBadgeData carries lightweight hydrated user identity for admin finance tables.
type UserBadgeData struct {
	AccountID string `json:"accountId"`
	UID       int64  `json:"uid,omitempty"`
	Username  string `json:"username,omitempty"`
	Nickname  string `json:"nickname,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
}

// AdminWalletPageData pairs a target user identity, wallet summary, and recent ledger entries.
type AdminWalletPageData struct {
	User    *UserBadgeData    `json:"user,omitempty"`
	Wallet  WalletData        `json:"wallet"`
	Entries []LedgerEntryData `json:"entries"`
}

// AdminDebitWalletRequest is the admin wallet reversal / clawback request body.
type AdminDebitWalletRequest struct {
	AmountCents      int64  `json:"amountCents"`
	Currency         string `json:"currency"`
	ReferenceOrderID string `json:"referenceOrderId"`
	Reason           string `json:"reason"`
	IdempotencyKey   string `json:"idempotencyKey"`
}

// AdminDebitWalletData summarizes an admin wallet reversal / clawback outcome.
type AdminDebitWalletData struct {
	TxID             string `json:"txId"`
	OrderID          string `json:"orderId"`
	ReferenceOrderID string `json:"referenceOrderId"`
	AccountID        string `json:"accountId"`
	UID              int64  `json:"uid"`
	Currency         string `json:"currency"`
	AmountCents      int64  `json:"amountCents"`
	BalanceAfter     int64  `json:"balanceAfter"`
	Idempotent       bool   `json:"idempotent"`
	CreatedAt        int64  `json:"createdAt"`
}

// AdminPaymentOrderData summarizes a commerce payment or adjustment order for finance inspection.
type AdminPaymentOrderData struct {
	OrderID            string         `json:"orderId"`
	TxID               string         `json:"txId,omitempty"`
	BuyerAccountID     string         `json:"buyerAccountId"`
	Buyer              *UserBadgeData `json:"buyer,omitempty"`
	RecipientAccountID string         `json:"recipientAccountId"`
	Recipient          *UserBadgeData `json:"recipient,omitempty"`
	WorkKind           string         `json:"workKind,omitempty"`
	WorkID             string         `json:"workId,omitempty"`
	Category           string         `json:"category"`
	PayMode            string         `json:"payMode"`
	Status             string         `json:"status"`
	GrossCents         int64          `json:"grossCents"`
	PlatformFeeCents   int64          `json:"platformFeeCents"`
	NetCents           int64          `json:"netCents"`
	Currency           string         `json:"currency"`
	SplitApplied       bool           `json:"splitApplied"`
	Provider           string         `json:"provider,omitempty"`
	ProviderTxID       string         `json:"providerTxId,omitempty"`
	DisputeReason      string         `json:"disputeReason,omitempty"`
	CreatedAt          int64          `json:"createdAt"`
	SettledAt          int64          `json:"settledAt,omitempty"`
	UpdatedAt          int64          `json:"updatedAt"`
}

// AdminCreditWalletData summarizes an admin/sandbox prepaid wallet top-up.
type AdminCreditWalletData struct {
	TxID         string `json:"txId"`
	OrderID      string `json:"orderId"`
	AccountID    string `json:"accountId"`
	UID          int64  `json:"uid"`
	Currency     string `json:"currency"`
	AmountCents  int64  `json:"amountCents"`
	BalanceAfter int64  `json:"balanceAfter"`
	Idempotent   bool   `json:"idempotent"`
	CreatedAt    int64  `json:"createdAt"`
}

// PaymentCallbackData summarizes an authenticated payment callback settlement outcome.
type PaymentCallbackData struct {
	OrderID          string `json:"orderId"`
	TxID             string `json:"txId,omitempty"`
	EventID          string `json:"eventId"`
	Status           string `json:"status"`
	GrossCents       int64  `json:"grossCents"`
	PlatformFeeCents int64  `json:"platformFeeCents"`
	NetCents         int64  `json:"netCents"`
	Currency         string `json:"currency"`
	SplitApplied     bool   `json:"splitApplied"`
	Idempotent       bool   `json:"idempotent"`
	SettledAt        int64  `json:"settledAt,omitempty"`
}

// RefundDisputeOrderData describes one settled order awaiting manual refund dispute review.
type RefundDisputeOrderData struct {
	OrderID            string         `json:"orderId"`
	TxID               string         `json:"txId,omitempty"`
	BuyerAccountID     string         `json:"buyerAccountId"`
	Buyer              *UserBadgeData `json:"buyer,omitempty"`
	RecipientAccountID string         `json:"recipientAccountId"`
	Recipient          *UserBadgeData `json:"recipient,omitempty"`
	Category           string         `json:"category"`
	WorkKind           string `json:"workKind,omitempty"`
	WorkID             string `json:"workId,omitempty"`
	Status             string `json:"status"`
	GrossCents         int64  `json:"grossCents"`
	PlatformFeeCents   int64  `json:"platformFeeCents"`
	NetCents           int64  `json:"netCents"`
	Currency           string `json:"currency"`
	SplitApplied       bool   `json:"splitApplied"`
	RefundEventID      string `json:"refundEventId,omitempty"`
	RefundProvider     string `json:"refundProvider,omitempty"`
	RefundProviderTxID string `json:"refundProviderTxId,omitempty"`
	DisputeReason      string `json:"disputeReason,omitempty"`
	SettledAt          int64  `json:"settledAt,omitempty"`
	UpdatedAt          int64  `json:"updatedAt"`
}

// RefundDisputeListData wraps paginated refund-disputed orders for admin review.
type RefundDisputeListData struct {
	Items []RefundDisputeOrderData `json:"items"`
}

// ResolveRefundDisputeRequest specifies the admin resolution action for a disputed refund.
type ResolveRefundDisputeRequest struct {
	Action string `json:"action"` // "complete_refund" | "dismiss"
	Reason string `json:"reason"`
}

// CreateChargeRequest is the request body for creating a single tip / charging order.
type CreateChargeRequest struct {
	RecipientUID   int64  `json:"recipientUid"`
	WorkKind       string `json:"workKind"`
	WorkID         string `json:"workId"`
	AmountCents    int64  `json:"amountCents"`
	Currency       string `json:"currency"`
	PayMode        string `json:"payMode"`
	Anonymous      bool   `json:"anonymous"`
	Message        string `json:"message"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// PaymentIntentData represents the checkout payment intent returned for callback-mode orders.
type PaymentIntentData struct {
	Provider      string            `json:"provider"`
	ProviderRef   string            `json:"providerRef"`
	OrderID       string            `json:"orderId"`
	Status        string            `json:"status"`
	CheckoutURL   string            `json:"checkoutUrl,omitempty"`
	ClientPayload map[string]string `json:"clientPayload,omitempty"`
	ExpiresAt     int64             `json:"expiresAt,omitempty"`
}

// ChargeData is the wire representation of a tip / charging order.
type ChargeData struct {
	OrderID            string `json:"orderId"`
	BuyerAccountID     string `json:"buyerAccountId,omitempty"`
	BuyerUID           int64  `json:"buyerUid,omitempty"`
	RecipientAccountID string `json:"recipientAccountId"`
	RecipientUID       int64  `json:"recipientUid"`
	WorkKind           string `json:"workKind,omitempty"`
	WorkID             string `json:"workId,omitempty"`
	AmountCents        int64  `json:"amountCents"`
	PlatformFeeCents   int64  `json:"platformFeeCents"`
	NetCents           int64  `json:"netCents"`
	Currency           string `json:"currency"`
	PayMode            string `json:"payMode"`
	Status             string `json:"status"`
	Anonymous          bool   `json:"anonymous"`
	Message            string `json:"message,omitempty"`
	TxID               string `json:"txId,omitempty"`
	SplitApplied       bool   `json:"splitApplied"`
	MonthKey           string `json:"monthKey"`
	CreatedAt          int64  `json:"createdAt"`
	SettledAt          int64  `json:"settledAt,omitempty"`
}

// CreateChargeData wraps a created charge with buyer balance and optional checkout intent.
type CreateChargeData struct {
	Charge            ChargeData         `json:"charge"`
	BuyerBalanceAfter int64              `json:"buyerBalanceAfter"`
	Idempotent        bool               `json:"idempotent"`
	PaymentIntent     *PaymentIntentData `json:"paymentIntent,omitempty"`
}

// ThankYouSupporterData is one ranked entry on a monthly or all-time thank-you board.
type ThankYouSupporterData struct {
	Rank          int    `json:"rank"`
	Anonymous     bool   `json:"anonymous"`
	SupporterUID  int64  `json:"supporterUid,omitempty"`
	Username      string `json:"username,omitempty"`
	Nickname      string `json:"nickname,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
	TotalCents    int64  `json:"totalCents"`
	ChargeCount   int64  `json:"chargeCount"`
	LastMessage   string `json:"lastMessage,omitempty"`
	LastChargedAt int64  `json:"lastChargedAt"`
}

// ThankYouBoardData wraps a ranked thank-you leaderboard slice.
type ThankYouBoardData struct {
	Scope     string                  `json:"scope"`
	Period    string                  `json:"period"`
	PeriodKey string                  `json:"periodKey"`
	TargetID  string                  `json:"targetId"`
	WorkKind  string                  `json:"workKind,omitempty"`
	Items     []ThankYouSupporterData `json:"items"`
}

// CreateSponsorshipTierRequest creates one creator monthly sponsorship tier.
type CreateSponsorshipTierRequest struct {
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	PriceCents            int64    `json:"priceCents"`
	Currency              string   `json:"currency"`
	Rank                  int      `json:"rank"`
	AllowOriginalDownload bool     `json:"allowOriginalDownload"`
	Perks                 []string `json:"perks"`
	Active                *bool    `json:"active"`
}

// UpdateSponsorshipTierRequest partially updates an existing sponsorship tier.
type UpdateSponsorshipTierRequest struct {
	Name                  *string   `json:"name"`
	Description           *string   `json:"description"`
	PriceCents            *int64    `json:"priceCents"`
	Rank                  *int      `json:"rank"`
	AllowOriginalDownload *bool     `json:"allowOriginalDownload"`
	Perks                 *[]string `json:"perks"`
	Active                *bool     `json:"active"`
}

// SponsorshipTierData is the wire representation of a creator sponsorship tier.
type SponsorshipTierData struct {
	TierID                string   `json:"tierId"`
	CreatorUID            int64    `json:"creatorUid"`
	Name                  string   `json:"name"`
	Description           string   `json:"description,omitempty"`
	PriceCents            int64    `json:"priceCents"`
	Currency              string   `json:"currency"`
	Rank                  int      `json:"rank"`
	AllowOriginalDownload bool     `json:"allowOriginalDownload"`
	Perks                 []string `json:"perks"`
	Active                bool     `json:"active"`
	CreatedAt             int64    `json:"createdAt"`
	UpdatedAt             int64    `json:"updatedAt"`
}

// SubscribeSponsorshipRequest subscribes or upgrades to a creator's sponsorship tier.
type SubscribeSponsorshipRequest struct {
	TierID         string `json:"tierId"`
	AutoRenew      *bool  `json:"autoRenew"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// RenewSponsorshipRequest manually renews or reactivates a sponsorship subscription.
type RenewSponsorshipRequest struct {
	IdempotencyKey string `json:"idempotencyKey"`
}

// SponsorshipData represents one monthly sponsorship relationship.
type SponsorshipData struct {
	SponsorshipID         string `json:"sponsorshipId"`
	SubscriberUID         int64  `json:"subscriberUid"`
	SubscriberNickname    string `json:"subscriberNickname,omitempty"`
	SubscriberAvatar      string `json:"subscriberAvatar,omitempty"`
	CreatorUID            int64  `json:"creatorUid"`
	CreatorNickname       string `json:"creatorNickname,omitempty"`
	CreatorAvatar         string `json:"creatorAvatar,omitempty"`
	TierID                string `json:"tierId"`
	TierName              string `json:"tierName"`
	TierRank              int    `json:"tierRank"`
	PriceCents            int64  `json:"priceCents"`
	Currency              string `json:"currency"`
	AllowOriginalDownload bool   `json:"allowOriginalDownload"`
	Status                string `json:"status"`
	AutoRenew             bool   `json:"autoRenew"`
	CurrentPeriodStart    int64  `json:"currentPeriodStart"`
	CurrentPeriodEnd      int64  `json:"currentPeriodEnd"`
	GraceEndsAt           int64  `json:"graceEndsAt,omitempty"`
	CanceledAt            int64  `json:"canceledAt,omitempty"`
	RenewalCount          int    `json:"renewalCount"`
	CreatedAt             int64  `json:"createdAt"`
	UpdatedAt             int64  `json:"updatedAt"`
}

// SponsorshipMutationData pairs an updated sponsorship with its settlement summary.
type SponsorshipMutationData struct {
	Sponsorship       SponsorshipData `json:"sponsorship"`
	TxID              string          `json:"txId"`
	OrderID           string          `json:"orderId"`
	GrossCents        int64           `json:"grossCents"`
	PlatformFeeCents  int64           `json:"platformFeeCents"`
	NetCents          int64           `json:"netCents"`
	BuyerBalanceAfter int64           `json:"buyerBalanceAfter"`
	Idempotent        bool            `json:"idempotent"`
}

// TelemetryItemRequest carries one work's period metrics for incentive ingestion.
type TelemetryItemRequest struct {
	WorkKind                   string  `json:"workKind"`
	WorkID                     string  `json:"workId"`
	CreatorUID                 int64   `json:"creatorUid"`
	CreatorAccountID           string  `json:"creatorAccountId"`
	EffectiveCompletionSeconds float64 `json:"effectiveCompletionSeconds"`
	WeightedInteractions       float64 `json:"weightedInteractions"`
	WindowStart                int64   `json:"windowStart"`
	WindowEnd                  int64   `json:"windowEnd"`
}

// IngestTelemetryRequest submits a batch of work telemetry rows for a monthly period.
type IngestTelemetryRequest struct {
	PeriodKey string                 `json:"periodKey"`
	Mode      string                 `json:"mode"`
	Items     []TelemetryItemRequest `json:"items"`
}

// IngestTelemetryData reports the count of ingested telemetry records.
type IngestTelemetryData struct {
	PeriodKey string `json:"periodKey"`
	Upserted  int    `json:"upserted"`
}

// TriggerIncentiveRunRequest manually triggers periodic incentive settlement or dry-run preview.
type TriggerIncentiveRunRequest struct {
	PeriodKey string `json:"periodKey"`
	DryRun    bool   `json:"dryRun,omitempty"`
}

// IncentiveRunData summarizes one periodic creator incentive settlement run or dry-run preview.
type IncentiveRunData struct {
	RunID               string                   `json:"runId"`
	PeriodKey           string                   `json:"periodKey"`
	PoolBudgetCents     int64                    `json:"poolBudgetCents"`
	Currency            string                   `json:"currency"`
	DistributedCents    int64                    `json:"distributedCents"`
	TotalQualityScore   float64                  `json:"totalQualityScore"`
	EligibleWorkCount   int                      `json:"eligibleWorkCount"`
	ExcludedWorkCount   int                      `json:"excludedWorkCount"`
	SettledCreatorCount int                      `json:"settledCreatorCount"`
	Status              string                   `json:"status"`
	TriggeredBy         string                   `json:"triggeredBy"`
	Idempotent          bool                     `json:"idempotent"`
	DryRun              bool                     `json:"dryRun,omitempty"`
	PreviewStatements   []IncentiveStatementData `json:"previewStatements,omitempty"`
	StartedAt           int64                    `json:"startedAt"`
	CompletedAt         int64                    `json:"completedAt,omitempty"`
}

// IncentiveWorkLineData shows one work's anti-fraud score and creator payout line.
type IncentiveWorkLineData struct {
	WorkKind          string  `json:"workKind"`
	WorkID            string  `json:"workId"`
	RawScore          float64 `json:"rawScore"`
	FraudFactor       float64 `json:"fraudFactor"`
	AdjustedScore     float64 `json:"adjustedScore"`
	GrossWorkCents    int64   `json:"grossWorkCents"`
	CreatorShareCents int64   `json:"creatorShareCents"`
	SplitApplied      bool    `json:"splitApplied"`
	Role              string  `json:"role,omitempty"`
}

// IncentiveStatementData represents one creator's monthly incentive payout statement.
type IncentiveStatementData struct {
	StatementID        string                  `json:"statementId"`
	RunID              string                  `json:"runId"`
	PeriodKey          string                  `json:"periodKey"`
	CreatorAccountID   string                  `json:"creatorAccountId,omitempty"`
	Creator            *UserBadgeData          `json:"creator,omitempty"`
	Currency           string                  `json:"currency"`
	TotalPayoutCents   int64                   `json:"totalPayoutCents"`
	TotalAdjustedScore float64                 `json:"totalAdjustedScore"`
	WorkBreakdown      []IncentiveWorkLineData `json:"workBreakdown"`
	TxIDs              []string                `json:"txIds"`
	SettledAt          int64                   `json:"settledAt"`
}

// SplitRuleInput specifies one co-creator revenue share in basis points.
type SplitRuleInput struct {
	UID       int64  `json:"uid"`
	AccountID string `json:"accountId"`
	Role      string `json:"role"`
	ShareBps  int    `json:"shareBps"`
}

// ProposeSplitAgreementRequest proposes or updates a co-authored work split agreement.
type ProposeSplitAgreementRequest struct {
	Rules []SplitRuleInput `json:"rules"`
}

// RespondSplitAgreementRequest accepts or rejects a pending co-creator split proposal.
type RespondSplitAgreementRequest struct {
	Action string `json:"action"`
}

// SplitRuleData shows one co-creator split leg and its acceptance state.
type SplitRuleData struct {
	AccountID  string `json:"accountId"`
	UID        int64  `json:"uid,omitempty"`
	Role       string `json:"role,omitempty"`
	ShareBps   int    `json:"shareBps"`
	Accepted   bool   `json:"accepted"`
	AcceptedAt int64  `json:"acceptedAt,omitempty"`
}

// SplitAgreementData is the wire representation of a co-authored revenue split agreement.
type SplitAgreementData struct {
	AgreementID       string          `json:"agreementId"`
	WorkKind          string          `json:"workKind"`
	WorkID            string          `json:"workId"`
	ProposerAccountID string          `json:"proposerAccountId"`
	Status            string          `json:"status"`
	Rules             []SplitRuleData `json:"rules"`
	CreatedAt         int64           `json:"createdAt"`
	UpdatedAt         int64           `json:"updatedAt"`
	ActivatedAt       int64           `json:"activatedAt,omitempty"`
}

// WorkSplitAgreementData returns active, pending, and latest split agreements for a work.
type WorkSplitAgreementData struct {
	WorkKind string              `json:"workKind"`
	WorkID   string              `json:"workId"`
	Active   *SplitAgreementData `json:"active,omitempty"`
	Pending  *SplitAgreementData `json:"pending,omitempty"`
	Latest   *SplitAgreementData `json:"latest,omitempty"`
}

// SplitLedgerEntryData is one per-transaction co-creator split payout row.
type SplitLedgerEntryData struct {
	SplitEntryID  string `json:"splitEntryId"`
	TxID          string `json:"txId"`
	OrderID       string `json:"orderId,omitempty"`
	AgreementID   string `json:"agreementId,omitempty"`
	WorkKind      string `json:"workKind"`
	WorkID        string `json:"workId"`
	Category      string `json:"category"`
	Role          string `json:"role,omitempty"`
	ShareBps      int    `json:"shareBps"`
	GrossNetCents int64  `json:"grossNetCents"`
	AmountCents   int64  `json:"amountCents"`
	Currency      string `json:"currency"`
	CreatedAt     int64  `json:"createdAt"`
}
