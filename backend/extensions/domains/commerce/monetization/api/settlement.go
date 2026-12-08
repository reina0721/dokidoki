// Package api defines the public domain contracts, cross-leaf settlement port,
// data structures, and sentinel errors owned by domains.monetization.
package api

import "context"

// SettlementLeg represents one explicit net-revenue split recipient leg passed to ChargeBuyer.
// Declared as an unnamed struct alias so sibling leaves bind statically without importing monetization/api.
type SettlementLeg = struct {
	RecipientAccountID string
	Role               string
	AmountCents        int64
}

// ChargeBuyerInput carries parameters for an atomic buyer-to-recipient settlement debit.
type ChargeBuyerInput = struct {
	OrderID            string
	BuyerAccountID     string
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	Category           string
	AmountCents        int64
	Currency           string
	CommissionBps      int
	ExtraSplit         []SettlementLeg
	IdempotencyKey     string
	Now                int64
}

// SettlementResult summarizes one atomic settlement, escrow freeze, release, or refund.
type SettlementResult = struct {
	TxID              string
	OrderID           string
	Status            string
	GrossCents        int64
	PlatformFeeCents  int64
	NetCents          int64
	Currency          string
	BuyerBalanceAfter int64
	SplitApplied      bool
	Idempotent        bool
}

// EscrowFreezeInput freezes prepaid funds from a payer wallet into a dedicated escrow hold.
type EscrowFreezeInput = struct {
	EscrowID       string
	PayerAccountID string
	Category       string
	RefID          string
	AmountCents    int64
	Currency       string
	IdempotencyKey string
	Now            int64
}

// EscrowReleaseInput releases all or part of a held escrow to a recipient or co-creator split.
type EscrowReleaseInput = struct {
	EscrowID           string
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	CommissionBps      int
	AmountCents        int64
	IdempotencyKey     string
	Now                int64
}

// EscrowRefundInput refunds all or part of a held escrow back to the payer wallet.
type EscrowRefundInput = struct {
	EscrowID       string
	AmountCents    int64
	IdempotencyKey string
	Now            int64
}

// SettlementPort is the narrow cross-leaf port provided as "commerce.settlement@1.0.0".
type SettlementPort interface {
	ChargeBuyer(ctx context.Context, in ChargeBuyerInput) (SettlementResult, error)
	FreezeEscrow(ctx context.Context, in EscrowFreezeInput) (SettlementResult, error)
	ReleaseEscrow(ctx context.Context, in EscrowReleaseInput) (SettlementResult, error)
	RefundEscrow(ctx context.Context, in EscrowRefundInput) (SettlementResult, error)
	GetWalletBalance(ctx context.Context, accountID, currency string) (int64, error)
}
