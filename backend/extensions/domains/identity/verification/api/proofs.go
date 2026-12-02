// Package api declares the verification capabilities consumed by other units.
package api

import "context"

// Codes verifies one-time proofs for registration, login and credential changes.
// A refused proof may implement BusinessRejected() bool. Callers select public
// text locally and use errors.Is/As to inspect cancellation or a storage cause.
type Codes interface {
	VerifyEmail(ctx context.Context, email, code, purpose string) error
	VerifyAccount(ctx context.Context, uuid, token, code, purpose string) error
	VerifyLoginTOTP(ctx context.Context, uuid, token, code string) error
}

// Proofs is the contract of verification.proof@1. FactorState serves the public
// email lookup and the authenticated UUID lookup. Pointers preserve optional
// response fields for an unknown account or a factor without a creation time.
type Proofs interface {
	Codes
	FactorState(ctx context.Context, uuid, token, email string, byEmail bool) (success bool, message string, have2FA *bool, kind string, created *int64)
}
