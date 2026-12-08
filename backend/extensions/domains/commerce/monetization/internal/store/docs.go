package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

type walletDoc struct {
	ID                     string `store:"_id"`
	AccountID              string `store:"accountId"`
	Currency               string `store:"currency"`
	BalanceCents           int64  `store:"balanceCents"`
	FrozenCents            int64  `store:"frozenCents"`
	EarningsAvailableCents int64  `store:"earningsAvailableCents"`
	DisputedRefundCount    int64  `store:"disputedRefundCount,omitempty"`
	DisputedEarningsCents  int64  `store:"disputedEarningsCents,omitempty"`
	TotalCreditedCents     int64  `store:"totalCreditedCents"`
	TotalDebitedCents      int64  `store:"totalDebitedCents"`
	Version                int64  `store:"version"`
	CreatedAt              int64  `store:"createdAt"`
	UpdatedAt              int64  `store:"updatedAt"`
}

func toWallet(d walletDoc) api.Wallet {
	return api.Wallet{
		AccountID:                d.AccountID,
		Currency:                 d.Currency,
		BalanceCents:             d.BalanceCents,
		FrozenCents:              d.FrozenCents,
		EarningsAvailableCents:   d.EarningsAvailableCents,
		DisputedRefundCount:      d.DisputedRefundCount,
		DisputedEarningsCents:    d.DisputedEarningsCents,
		EarningsWithdrawalFrozen: d.DisputedRefundCount > 0,
		TotalCreditedCents:       d.TotalCreditedCents,
		TotalDebitedCents:        d.TotalDebitedCents,
		Version:                  d.Version,
		CreatedAt:                d.CreatedAt,
		UpdatedAt:                d.UpdatedAt,
	}
}

type paymentOrderDoc struct {
	ExtraSplitHash     string `store:"extraSplitHash,omitempty"`
	ID                 string `store:"_id"`
	OrderID            string `store:"orderId"`
	IdempotencyKey     string `store:"idempotencyKey,omitempty"`
	TxID               string `store:"txId"`
	BuyerAccountID     string `store:"buyerAccountId"`
	RecipientAccountID string `store:"recipientAccountId"`
	WorkKind           string `store:"workKind,omitempty"`
	WorkID             string `store:"workId,omitempty"`
	Category           string `store:"category"`
	PayMode            string `store:"payMode"`
	Status             string `store:"status"`
	GrossCents         int64  `store:"grossCents"`
	PlatformFeeCents   int64  `store:"platformFeeCents"`
	NetCents           int64  `store:"netCents"`
	Currency           string `store:"currency"`
	CommissionBps      int    `store:"commissionBps"`
	SplitApplied       bool   `store:"splitApplied"`
	Provider           string `store:"provider,omitempty"`
	ProviderTxID       string `store:"providerTxId,omitempty"`
	CallbackEventID    string `store:"callbackEventId,omitempty"`
	RefundEventID      string `store:"refundEventId,omitempty"`
	RefundTxID         string `store:"refundTxId,omitempty"`
	RefundProvider     string `store:"refundProvider,omitempty"`
	RefundProviderTxID string `store:"refundProviderTxId,omitempty"`
	RefundedAt         int64  `store:"refundedAt,omitempty"`
	DisputeReason      string `store:"disputeReason,omitempty"`
	BuyerBalanceAfter  int64  `store:"buyerBalanceAfter"`
	CreatedAt          int64  `store:"createdAt"`
	SettledAt          int64  `store:"settledAt,omitempty"`
	UpdatedAt          int64  `store:"updatedAt"`
}

type escrowOpDoc struct {
	RequestedAmount   *int64 `store:"requestedAmount,omitempty"`
	Recipient         string `store:"recipient,omitempty"`
	WorkKind          string `store:"workKind,omitempty"`
	WorkID            string `store:"workId,omitempty"`
	CommissionBps     int    `store:"commissionBps,omitempty"`
	IdempotencyKey    string `store:"idempotencyKey"`
	Op                string `store:"op"` // "release" | "refund"
	TxID              string `store:"txId"`
	StatusAfter       string `store:"statusAfter"`
	GrossCents        int64  `store:"grossCents"`
	PlatformFeeCents  int64  `store:"platformFeeCents"`
	NetCents          int64  `store:"netCents"`
	BuyerBalanceAfter int64  `store:"buyerBalanceAfter"`
	SplitApplied      bool   `store:"splitApplied"`
	CreatedAt         int64  `store:"createdAt"`
}

type escrowDoc struct {
	ID                   string        `store:"_id"`
	EscrowID             string        `store:"escrowId"`
	PayerAccountID       string        `store:"payerAccountId"`
	Category             string        `store:"category"`
	RefID                string        `store:"refId,omitempty"`
	Currency             string        `store:"currency"`
	Status               string        `store:"status"`
	HeldCents            int64         `store:"heldCents"`
	ReleasedCents        int64         `store:"releasedCents"`
	RefundedCents        int64         `store:"refundedCents"`
	FreezeTxID           string        `store:"freezeTxId"`
	FreezeIdempotencyKey string        `store:"freezeIdempotencyKey,omitempty"`
	PayerBalanceAfter    int64         `store:"payerBalanceAfter"`
	Operations           []escrowOpDoc `store:"operations,omitempty"`
	CreatedAt            int64         `store:"createdAt"`
	UpdatedAt            int64         `store:"updatedAt"`
}

func toEscrowRecord(d escrowDoc) api.EscrowRecord {
	return api.EscrowRecord{
		EscrowID:       d.EscrowID,
		PayerAccountID: d.PayerAccountID,
		Category:       d.Category,
		RefID:          d.RefID,
		Currency:       d.Currency,
		Status:         d.Status,
		HeldCents:      d.HeldCents,
		ReleasedCents:  d.ReleasedCents,
		RefundedCents:  d.RefundedCents,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
}

type ledgerEntryDoc struct {
	ID            string `store:"_id"`
	EntryID       string `store:"entryId"`
	TxID          string `store:"txId"`
	DebitAccount  string `store:"debitAccount"`
	CreditAccount string `store:"creditAccount"`
	AmountCents   int64  `store:"amountCents"`
	Currency      string `store:"currency"`
	Category      string `store:"category"`
	OrderID       string `store:"orderId,omitempty"`
	WorkKind      string `store:"workKind,omitempty"`
	WorkID        string `store:"workId,omitempty"`
	CreatedAt     int64  `store:"createdAt"`
}

func toLedgerEntry(d ledgerEntryDoc) api.LedgerEntry {
	return api.LedgerEntry{
		EntryID:       d.EntryID,
		TxID:          d.TxID,
		DebitAccount:  d.DebitAccount,
		CreditAccount: d.CreditAccount,
		AmountCents:   d.AmountCents,
		Currency:      d.Currency,
		Category:      d.Category,
		OrderID:       d.OrderID,
		WorkKind:      d.WorkKind,
		WorkID:        d.WorkID,
		CreatedAt:     d.CreatedAt,
	}
}

type chargeDoc struct {
	ID                 string `store:"_id"`
	OrderID            string `store:"orderId"`
	BuyerAccountID     string `store:"buyerAccountId"`
	BuyerUID           int64  `store:"buyerUid"`
	RecipientAccountID string `store:"recipientAccountId"`
	RecipientUID       int64  `store:"recipientUid"`
	WorkKind           string `store:"workKind,omitempty"`
	WorkID             string `store:"workId,omitempty"`
	AmountCents        int64  `store:"amountCents"`
	PlatformFeeCents   int64  `store:"platformFeeCents"`
	NetCents           int64  `store:"netCents"`
	Currency           string `store:"currency"`
	PayMode            string `store:"payMode"`
	Status             string `store:"status"`
	Anonymous          bool   `store:"anonymous"`
	Message            string `store:"message,omitempty"`
	TxID               string `store:"txId,omitempty"`
	SplitApplied       bool   `store:"splitApplied"`
	IdempotencyKey     string `store:"idempotencyKey,omitempty"`
	MonthKey           string `store:"monthKey"`
	CreatedAt          int64  `store:"createdAt"`
	SettledAt          int64  `store:"settledAt,omitempty"`
	UpdatedAt          int64  `store:"updatedAt"`
}

func toCharge(d chargeDoc) api.Charge {
	return api.Charge{
		OrderID:            d.OrderID,
		BuyerAccountID:     d.BuyerAccountID,
		BuyerUID:           d.BuyerUID,
		RecipientAccountID: d.RecipientAccountID,
		RecipientUID:       d.RecipientUID,
		WorkKind:           d.WorkKind,
		WorkID:             d.WorkID,
		AmountCents:        d.AmountCents,
		PlatformFeeCents:   d.PlatformFeeCents,
		NetCents:           d.NetCents,
		Currency:           d.Currency,
		PayMode:            d.PayMode,
		Status:             d.Status,
		Anonymous:          d.Anonymous,
		Message:            d.Message,
		TxID:               d.TxID,
		SplitApplied:       d.SplitApplied,
		IdempotencyKey:     d.IdempotencyKey,
		MonthKey:           d.MonthKey,
		CreatedAt:          d.CreatedAt,
		SettledAt:          d.SettledAt,
		UpdatedAt:          d.UpdatedAt,
	}
}

type thankYouAggDoc struct {
	ID                 string `store:"_id"`
	Scope              string `store:"scope"`
	TargetKey          string `store:"targetKey"`
	CreatorAccountID   string `store:"creatorAccountId,omitempty"`
	WorkKind           string `store:"workKind,omitempty"`
	WorkID             string `store:"workId,omitempty"`
	PeriodKey          string `store:"periodKey"`
	SupporterKey       string `store:"supporterKey"`
	SupporterAccountID string `store:"supporterAccountId,omitempty"`
	SupporterUID       int64  `store:"supporterUid,omitempty"`
	Anonymous          bool   `store:"anonymous"`
	TotalCents         int64  `store:"totalCents"`
	ChargeCount        int64  `store:"chargeCount"`
	LastMessage        string `store:"lastMessage,omitempty"`
	LastChargedAt      int64  `store:"lastChargedAt"`
	UpdatedAt          int64  `store:"updatedAt"`
}

type sponsorshipTierDoc struct {
	ID                    string   `store:"_id"`
	TierID                string   `store:"tierId"`
	CreatorAccountID      string   `store:"creatorAccountId"`
	CreatorUID            int64    `store:"creatorUid"`
	Name                  string   `store:"name"`
	Description           string   `store:"description,omitempty"`
	PriceCents            int64    `store:"priceCents"`
	Currency              string   `store:"currency"`
	Rank                  int      `store:"rank"`
	AllowOriginalDownload bool     `store:"allowOriginalDownload"`
	Perks                 []string `store:"perks"`
	Active                bool     `store:"active"`
	CreatedAt             int64    `store:"createdAt"`
	UpdatedAt             int64    `store:"updatedAt"`
}

func toSponsorshipTier(d sponsorshipTierDoc) api.SponsorshipTier {
	perks := slices.Clone(d.Perks)
	if perks == nil {
		perks = []string{}
	}
	return api.SponsorshipTier{
		TierID:                d.TierID,
		CreatorAccountID:      d.CreatorAccountID,
		CreatorUID:            d.CreatorUID,
		Name:                  d.Name,
		Description:           d.Description,
		PriceCents:            d.PriceCents,
		Currency:              d.Currency,
		Rank:                  d.Rank,
		AllowOriginalDownload: d.AllowOriginalDownload,
		Perks:                 perks,
		Active:                d.Active,
		CreatedAt:             d.CreatedAt,
		UpdatedAt:             d.UpdatedAt,
	}
}

type sponsorshipDoc struct {
	ID                    string `store:"_id"`
	SponsorshipID         string `store:"sponsorshipId"`
	SubscriberAccountID   string `store:"subscriberAccountId"`
	SubscriberUID         int64  `store:"subscriberUid"`
	CreatorAccountID      string `store:"creatorAccountId"`
	CreatorUID            int64  `store:"creatorUid"`
	TierID                string `store:"tierId"`
	TierName              string `store:"tierName"`
	TierRank              int    `store:"tierRank"`
	PriceCents            int64  `store:"priceCents"`
	Currency              string `store:"currency"`
	AllowOriginalDownload bool   `store:"allowOriginalDownload"`
	Status                string `store:"status"`
	AutoRenew             bool   `store:"autoRenew"`
	CurrentPeriodStart    int64  `store:"currentPeriodStart"`
	CurrentPeriodEnd      int64  `store:"currentPeriodEnd"`
	GraceEndsAt           int64  `store:"graceEndsAt,omitempty"`
	CanceledAt            int64  `store:"canceledAt,omitempty"`
	LastOrderID           string `store:"lastOrderId,omitempty"`
	RenewalCount          int    `store:"renewalCount"`
	CreatedAt             int64  `store:"createdAt"`
	UpdatedAt             int64  `store:"updatedAt"`
}

func toSponsorship(d sponsorshipDoc) api.Sponsorship {
	return api.Sponsorship{
		SponsorshipID:         d.SponsorshipID,
		SubscriberAccountID:   d.SubscriberAccountID,
		SubscriberUID:         d.SubscriberUID,
		CreatorAccountID:      d.CreatorAccountID,
		CreatorUID:            d.CreatorUID,
		TierID:                d.TierID,
		TierName:              d.TierName,
		TierRank:              d.TierRank,
		PriceCents:            d.PriceCents,
		Currency:              d.Currency,
		AllowOriginalDownload: d.AllowOriginalDownload,
		Status:                d.Status,
		AutoRenew:             d.AutoRenew,
		CurrentPeriodStart:    d.CurrentPeriodStart,
		CurrentPeriodEnd:      d.CurrentPeriodEnd,
		GraceEndsAt:           d.GraceEndsAt,
		CanceledAt:            d.CanceledAt,
		LastOrderID:           d.LastOrderID,
		RenewalCount:          d.RenewalCount,
		CreatedAt:             d.CreatedAt,
		UpdatedAt:             d.UpdatedAt,
	}
}

type workTelemetryDoc struct {
	ID                         string  `store:"_id"`
	PeriodKey                  string  `store:"periodKey"`
	WorkKind                   string  `store:"workKind"`
	WorkID                     string  `store:"workId"`
	CreatorAccountID           string  `store:"creatorAccountId"`
	EffectiveCompletionSeconds float64 `store:"effectiveCompletionSeconds"`
	WeightedInteractions       float64 `store:"weightedInteractions"`
	WindowStart                int64   `store:"windowStart"`
	WindowEnd                  int64   `store:"windowEnd"`
	UpdatedAt                  int64   `store:"updatedAt"`
}

type incentiveRunDoc struct {
	ID                  string  `store:"_id"`
	RunID               string  `store:"runId"`
	PeriodKey           string  `store:"periodKey"`
	PoolBudgetCents     int64   `store:"poolBudgetCents"`
	Currency            string  `store:"currency"`
	DistributedCents    int64   `store:"distributedCents"`
	TotalQualityScore   float64 `store:"totalQualityScore"`
	EligibleWorkCount   int     `store:"eligibleWorkCount"`
	ExcludedWorkCount   int     `store:"excludedWorkCount"`
	SettledCreatorCount int     `store:"settledCreatorCount"`
	Status              string  `store:"status"`
	TriggeredBy         string  `store:"triggeredBy"`
	StartedAt           int64   `store:"startedAt"`
	CompletedAt         int64   `store:"completedAt,omitempty"`
	UpdatedAt           int64   `store:"updatedAt"`
}

func toIncentiveRun(d incentiveRunDoc, idempotent bool) api.IncentiveRun {
	return api.IncentiveRun{
		RunID:               d.RunID,
		PeriodKey:           d.PeriodKey,
		PoolBudgetCents:     d.PoolBudgetCents,
		Currency:            d.Currency,
		DistributedCents:    d.DistributedCents,
		TotalQualityScore:   d.TotalQualityScore,
		EligibleWorkCount:   d.EligibleWorkCount,
		ExcludedWorkCount:   d.ExcludedWorkCount,
		SettledCreatorCount: d.SettledCreatorCount,
		Status:              d.Status,
		TriggeredBy:         d.TriggeredBy,
		Idempotent:          idempotent,
		StartedAt:           d.StartedAt,
		CompletedAt:         d.CompletedAt,
	}
}

type incentiveWorkLineDoc struct {
	WorkKind          string  `store:"workKind"`
	WorkID            string  `store:"workId"`
	RawScore          float64 `store:"rawScore"`
	FraudFactor       float64 `store:"fraudFactor"`
	AdjustedScore     float64 `store:"adjustedScore"`
	GrossWorkCents    int64   `store:"grossWorkCents"`
	CreatorShareCents int64   `store:"creatorShareCents"`
	SplitApplied      bool    `store:"splitApplied"`
	Role              string  `store:"role,omitempty"`
}

type incentiveStatementDoc struct {
	ID                 string                 `store:"_id"`
	StatementID        string                 `store:"statementId"`
	RunID              string                 `store:"runId"`
	PeriodKey          string                 `store:"periodKey"`
	CreatorAccountID   string                 `store:"creatorAccountId"`
	Currency           string                 `store:"currency"`
	TotalPayoutCents   int64                  `store:"totalPayoutCents"`
	TotalAdjustedScore float64                `store:"totalAdjustedScore"`
	WorkBreakdown      []incentiveWorkLineDoc `store:"workBreakdown"`
	TxIDs              []string               `store:"txIds"`
	SettledAt          int64                  `store:"settledAt"`
	CreatedAt          int64                  `store:"createdAt"`
}

func toIncentiveStatement(d incentiveStatementDoc) api.IncentiveStatement {
	lines := make([]api.IncentiveWorkLine, 0, len(d.WorkBreakdown))
	for _, w := range d.WorkBreakdown {
		lines = append(lines, api.IncentiveWorkLine{
			WorkKind:          w.WorkKind,
			WorkID:            w.WorkID,
			RawScore:          w.RawScore,
			FraudFactor:       w.FraudFactor,
			AdjustedScore:     w.AdjustedScore,
			GrossWorkCents:    w.GrossWorkCents,
			CreatorShareCents: w.CreatorShareCents,
			SplitApplied:      w.SplitApplied,
			Role:              w.Role,
		})
	}
	txIDs := slices.Clone(d.TxIDs)
	if txIDs == nil {
		txIDs = []string{}
	}
	return api.IncentiveStatement{
		StatementID:        d.StatementID,
		RunID:              d.RunID,
		PeriodKey:          d.PeriodKey,
		CreatorAccountID:   d.CreatorAccountID,
		Currency:           d.Currency,
		TotalPayoutCents:   d.TotalPayoutCents,
		TotalAdjustedScore: d.TotalAdjustedScore,
		WorkBreakdown:      lines,
		TxIDs:              txIDs,
		SettledAt:          d.SettledAt,
		CreatedAt:          d.CreatedAt,
	}
}

type splitRuleDoc struct {
	AccountID  string `store:"accountId"`
	UID        int64  `store:"uid,omitempty"`
	Role       string `store:"role,omitempty"`
	ShareBps   int    `store:"shareBps"`
	Accepted   bool   `store:"accepted"`
	AcceptedAt int64  `store:"acceptedAt,omitempty"`
}

type splitAgreementDoc struct {
	ID                    string         `store:"_id"`
	AgreementID           string         `store:"agreementId"`
	WorkKind              string         `store:"workKind"`
	WorkID                string         `store:"workId"`
	ProposerAccountID     string         `store:"proposerAccountId"`
	ParticipantAccountIDs []string       `store:"participantAccountIds"`
	Status                string         `store:"status"`
	Rules                 []splitRuleDoc `store:"rules"`
	CreatedAt             int64          `store:"createdAt"`
	UpdatedAt             int64          `store:"updatedAt"`
	ActivatedAt           int64          `store:"activatedAt,omitempty"`
}

func toSplitAgreement(d splitAgreementDoc) api.SplitAgreement {
	rules := make([]api.SplitRuleWithAcceptance, 0, len(d.Rules))
	for _, r := range d.Rules {
		rules = append(rules, api.SplitRuleWithAcceptance{
			AccountID:  r.AccountID,
			UID:        r.UID,
			Role:       r.Role,
			ShareBps:   r.ShareBps,
			Accepted:   r.Accepted,
			AcceptedAt: r.AcceptedAt,
		})
	}
	return api.SplitAgreement{
		AgreementID:       d.AgreementID,
		WorkKind:          d.WorkKind,
		WorkID:            d.WorkID,
		ProposerAccountID: d.ProposerAccountID,
		Status:            d.Status,
		Rules:             rules,
		CreatedAt:         d.CreatedAt,
		UpdatedAt:         d.UpdatedAt,
		ActivatedAt:       d.ActivatedAt,
	}
}

type splitLedgerDoc struct {
	ID                 string `store:"_id"`
	SplitEntryID       string `store:"splitEntryId"`
	TxID               string `store:"txId"`
	OrderID            string `store:"orderId,omitempty"`
	AgreementID        string `store:"agreementId,omitempty"`
	WorkKind           string `store:"workKind"`
	WorkID             string `store:"workId"`
	Category           string `store:"category"`
	RecipientAccountID string `store:"recipientAccountId"`
	Role               string `store:"role,omitempty"`
	ShareBps           int    `store:"shareBps"`
	GrossNetCents      int64  `store:"grossNetCents"`
	AmountCents        int64  `store:"amountCents"`
	Currency           string `store:"currency"`
	CreatedAt          int64  `store:"createdAt"`
}

func toSplitLedgerEntry(d splitLedgerDoc) api.SplitLedgerEntry {
	return api.SplitLedgerEntry{
		SplitEntryID:       d.SplitEntryID,
		TxID:               d.TxID,
		OrderID:            d.OrderID,
		AgreementID:        d.AgreementID,
		WorkKind:           d.WorkKind,
		WorkID:             d.WorkID,
		Category:           d.Category,
		RecipientAccountID: d.RecipientAccountID,
		Role:               d.Role,
		ShareBps:           d.ShareBps,
		GrossNetCents:      d.GrossNetCents,
		AmountCents:        d.AmountCents,
		Currency:           d.Currency,
		CreatedAt:          d.CreatedAt,
	}
}
