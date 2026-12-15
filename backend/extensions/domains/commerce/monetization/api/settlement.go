// Package api defines the public domain contracts, cross-leaf settlement port,
// data structures, and sentinel errors owned by domains.monetization.
package api

import "github.com/reina0721/dokidoki/backend/contracts/domain"

import "context"

// SettlementLeg represents one explicit net-revenue split recipient leg passed to ChargeBuyer.
// Declared as an unnamed struct alias so sibling leaves bind statically without importing monetization/api.
type SettlementLeg = domain.SettlementLeg

// ChargeBuyerInput carries parameters for an atomic buyer-to-recipient settlement debit.
type ChargeBuyerInput = domain.ChargeBuyerInput

// SettlementResult summarizes one atomic settlement, escrow freeze, release, or refund.
type SettlementResult = domain.SettlementResult

// EscrowFreezeInput freezes prepaid funds from a payer wallet into a dedicated escrow hold.
type EscrowFreezeInput = domain.EscrowFreezeInput

// EscrowReleaseInput releases all or part of a held escrow to a recipient or co-creator split.
type EscrowReleaseInput = domain.EscrowReleaseInput

// EscrowRefundInput refunds all or part of a held escrow back to the payer wallet.
type EscrowRefundInput = domain.EscrowRefundInput

// SettlementPort is the narrow cross-leaf port provided as "commerce.settlement@1.0.0".
type SettlementPort interface {
	ChargeBuyer(ctx context.Context, in ChargeBuyerInput) (SettlementResult, error)
	FreezeEscrow(ctx context.Context, in EscrowFreezeInput) (SettlementResult, error)
	ReleaseEscrow(ctx context.Context, in EscrowReleaseInput) (SettlementResult, error)
	RefundEscrow(ctx context.Context, in EscrowRefundInput) (SettlementResult, error)
	GetWalletBalance(ctx context.Context, accountID, currency string) (int64, error)
}
