// Package billing defines storage- and provider-neutral contracts for integer
// minor-unit currency values, deterministic revenue splitting, and pluggable
// payment checkout/callback verification adapters.
package billing

import (
	"context"
	"errors"
	"slices"
	"strings"
)

const (
	// BasisPointsFull represents 100.00% in integer basis points.
	BasisPointsFull = 10000
)

var (
	ErrInvalidAmount    = errors.New("invalid monetary amount")
	ErrInvalidCurrency  = errors.New("invalid currency code")
	ErrInvalidSplitRule = errors.New("invalid split rules")
	ErrUnavailable      = errors.New("checkout provider unavailable")
	ErrInvalidSignature = errors.New("invalid payment callback signature")
)

// Money represents an exact monetary value in integer minor units (for example,
// cents or fen) paired with an uppercase ISO-4217 currency code.
type Money struct {
	AmountCents int64
	Currency    string
}

// NormalizeCurrency uppercases and validates a 3-letter ASCII currency code.
func NormalizeCurrency(raw string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if len(c) != 3 {
		return "", ErrInvalidCurrency
	}
	for i := 0; i < 3; i++ {
		if c[i] < 'A' || c[i] > 'Z' {
			return "", ErrInvalidCurrency
		}
	}
	return c, nil
}

// SplitRule assigns a percentage share in integer basis points (1..10000) to one recipient.
type SplitRule struct {
	RecipientAccountID string
	Role               string
	ShareBps           int
}

// SplitAllocation is one deterministic integer-cent allocation produced by ComputeSplit.
type SplitAllocation struct {
	RecipientAccountID string
	Role               string
	ShareBps           int
	AmountCents        int64
}

// ValidateSplitRules verifies that rules are non-empty, have unique non-empty
// recipients, positive basis points, and sum strictly to BasisPointsFull (10000).
func ValidateSplitRules(rules []SplitRule) error {
	if len(rules) == 0 {
		return ErrInvalidSplitRule
	}
	seen := make(map[string]bool, len(rules))
	total := 0
	for _, r := range rules {
		id := strings.TrimSpace(r.RecipientAccountID)
		if id == "" || r.ShareBps <= 0 || r.ShareBps > BasisPointsFull {
			return ErrInvalidSplitRule
		}
		if seen[id] {
			return ErrInvalidSplitRule
		}
		seen[id] = true
		total += r.ShareBps
	}
	if total != BasisPointsFull {
		return ErrInvalidSplitRule
	}
	return nil
}

// ComputeSplit distributes totalCents across rules using the deterministic
// largest-remainder method so that sum(allocations) == totalCents with zero
// rounding loss. Ties break by larger ShareBps, then lexicographical RecipientAccountID.
func ComputeSplit(totalCents int64, rules []SplitRule) ([]SplitAllocation, error) {
	if totalCents < 0 {
		return nil, ErrInvalidAmount
	}
	if err := ValidateSplitRules(rules); err != nil {
		return nil, err
	}
	type part struct {
		idx       int
		recipient string
		role      string
		bps       int
		base      int64
		rem       int64
	}
	parts := make([]part, len(rules))
	var distributed int64
	for i, r := range rules {
		num := totalCents * int64(r.ShareBps)
		base := num / BasisPointsFull
		rem := num % BasisPointsFull
		distributed += base
		parts[i] = part{
			idx:       i,
			recipient: strings.TrimSpace(r.RecipientAccountID),
			role:      strings.TrimSpace(r.Role),
			bps:       r.ShareBps,
			base:      base,
			rem:       rem,
		}
	}
	leftover := totalCents - distributed
	if leftover > 0 {
		order := make([]int, len(parts))
		for i := range order {
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int {
			pa, pb := parts[a], parts[b]
			if pa.rem != pb.rem {
				if pa.rem > pb.rem {
					return -1
				}
				return 1
			}
			if pa.bps != pb.bps {
				if pa.bps > pb.bps {
					return -1
				}
				return 1
			}
			return strings.Compare(pa.recipient, pb.recipient)
		})
		for i := int64(0); i < leftover; i++ {
			parts[order[i]].base++
		}
	}
	out := make([]SplitAllocation, len(parts))
	for i, p := range parts {
		out[i] = SplitAllocation{
			RecipientAccountID: p.recipient,
			Role:               p.role,
			ShareBps:           p.bps,
			AmountCents:        p.base,
		}
	}
	return out, nil
}

// ComputeFee splits grossCents into (platformFeeCents, netCents) using integer
// floor division so platformFeeCents + netCents == grossCents.
func ComputeFee(grossCents int64, commissionBps int) (feeCents int64, netCents int64, err error) {
	if grossCents < 0 || commissionBps < 0 || commissionBps > BasisPointsFull {
		return 0, 0, ErrInvalidAmount
	}
	feeCents = (grossCents * int64(commissionBps)) / BasisPointsFull
	netCents = grossCents - feeCents
	return feeCents, netCents, nil
}

// PaymentIntentRequest asks a checkout provider to prepare a payment session for an order.
type PaymentIntentRequest struct {
	OrderID        string
	BuyerAccountID string
	Channel        string
	Amount         Money
	Subject        string
	IdempotencyKey string
	ReturnURL      string
	ExpiresAt      int64
}

// PaymentIntent describes the provider-issued payment session returned to the client.
type PaymentIntent struct {
	Provider       string
	ProviderRef    string
	OrderID        string
	Status         string // "pending", "paid", "failed"
	CheckoutURL    string
	ClientPayload  map[string]string
	ExpiresAt      int64
}

// CallbackPayload carries raw signed webhook data delivered by an upstream payment provider.
type CallbackPayload struct {
	Provider  string
	Headers   map[string]string
	RawBody   []byte
	Signature string
	Timestamp string
}

// CallbackVerification is the authenticated settlement event parsed from a callback.
type CallbackVerification struct {
	OrderID         string
	Provider        string
	ProviderTxID    string
	EventID         string
	Status          string // "paid", "failed", "refunded"
	AmountCents     int64
	Currency        string
	SettledAtMillis int64
}

// CheckoutProvider is the neutral seam ("billing.checkout@1") implemented by internal
// prepaid/callback adapters and future external payment gateways.
type CheckoutProvider interface {
	CreateIntent(ctx context.Context, req PaymentIntentRequest) (PaymentIntent, error)
	VerifyCallback(ctx context.Context, payload CallbackPayload) (CallbackVerification, error)
}
