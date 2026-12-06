package session

import (
	"context"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
)

// DefaultSessionTTL is the sliding/absolute lifetime for a newly issued session (30 days).
const DefaultSessionTTL = 30 * 24 * time.Hour

func (s *Accounts) Login(ctx context.Context, in signin.Input) signin.Result {
	if !identifier.Email.MatchString(in.Email) || in.Password == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if len(in.Password) > credentials.MaxPasswordBytes {
		return signin.Result{Decision: signin.PasswordTooLong}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed, retryAfter := admission.BeginWithRetry(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied, RetryAfterSeconds: retryAfter}
	}
	defer release()
	record, err := s.Store.ByEmail(ctx, in.Email)
	if api.IsMissing(err) {
		return signin.Result{Decision: signin.AccountMissing, Email: in.Email}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if record.UUID == "" || record.UID == nil {
		return signin.Result{Decision: signin.CredentialsIncomplete}
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.Password); err != nil {
		reply := signin.Result{Decision: signin.PasswordMismatch, Email: in.Email, PasswordHint: record.PasswordHint}
		if fault.Is(err, credentials.ErrPasswordMismatch) {
			return reply
		}
		reply.Decision, reply.Cause = signin.PasswordCheckFailed, err
		return reply
	}
	now := clock.Now(s.Clock).UnixMilli()
	if record.IsBanned(now) {
		return signin.Result{Decision: signin.AccountBanned, BannedUntil: record.BannedUntil, Email: in.Email}
	}
	factor := "none"
	switch record.Factor {
	case "totp":
		factor = "totp"
		if in.OTP == "" {
			return signin.Result{Decision: signin.TOTPRequired, Factor: factor}
		}
		if err = s.Proofs.VerifyLoginTOTP(ctx, record.UUID, record.Token, in.OTP); err != nil {
			return signin.Result{Decision: signin.TOTPFailed, Factor: factor, Cause: err}
		}
	case "email":
		factor = "email"
		if in.Code == "" {
			return signin.Result{Decision: signin.EmailCodeRequired, Factor: factor}
		}
		if len(in.Code) != 6 {
			return signin.Result{Decision: signin.EmailCodeMalformed, Factor: factor}
		}
		if err = s.Proofs.VerifyEmail(ctx, record.EmailLower, in.Code, "login"); err != nil {
			return signin.Result{Decision: signin.EmailProofFailed, Factor: factor, Cause: err}
		}
	}
	rawToken, err := credentials.NewOpaqueToken()
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	expiresAt := now + DefaultSessionTTL.Milliseconds()
	sessionID, err := s.Store.CreateSession(ctx, record.UUID, *record.UID, rawToken, in.UserAgent, now, expiresAt)
	if err != nil {
		return signin.Result{Decision: signin.SessionCreateFailed, Cause: err}
	}
	return signin.Result{
		Decision:  signin.Authenticated,
		Email:     in.Email,
		UID:       record.UID,
		AccountID: record.UUID,
		SessionID: sessionID,
		Token:     rawToken,
		ExpiresAt: expiresAt,
		Factor:    factor,
	}
}
