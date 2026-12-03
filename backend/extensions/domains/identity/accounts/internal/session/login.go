package session

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
	"golang.org/x/crypto/bcrypt"
)

func (s *Accounts) Login(ctx context.Context, in signin.Input) signin.Result {
	if !identifier.Email.MatchString(in.Email) || in.PasswordHash == "" {
		return signin.Result{Decision: signin.InvalidInput}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return signin.Result{Decision: signin.OriginDenied}
	}
	release, allowed := admission.Begin(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return signin.Result{Decision: signin.CapacityDenied}
	}
	defer release()
	record, err := s.Store.ByEmail(ctx, in.Email)
	if api.IsMissing(err) {
		return signin.Result{Decision: signin.AccountMissing, Email: in.Email}
	}
	if err != nil {
		return signin.Result{Decision: signin.AccountReadFailed, Cause: err}
	}
	if record.Token == "" || record.Hint == "" || record.UUID == "" || record.UID == nil {
		return signin.Result{Decision: signin.CredentialsIncomplete}
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.PasswordHash); err != nil {
		reply := signin.Result{Decision: signin.PasswordMismatch, Email: in.Email, PasswordHint: record.PasswordHint}
		if fault.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return reply
		}
		reply.Decision, reply.Cause = signin.PasswordCheckFailed, err
		return reply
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
	return signin.Result{Decision: signin.Authenticated, Email: in.Email, UID: record.UID, UUID: record.UUID, Token: record.Token, Hint: record.Hint, Factor: factor}
}
