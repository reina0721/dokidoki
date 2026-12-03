package devices

import (
	"context"
	"errors"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/action"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"golang.org/x/crypto/bcrypt"
)

func factorRecoveryCodes(ctx context.Context, random entropy.Generator) (*action.MethodData, []string, string, error) {
	const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if random == nil {
		random = entropy.GenerateFunc(gonanoid.Generate)
	}
	recovery, err := random.Generate(alphabet, 24)
	if err != nil {
		return nil, nil, "", err
	}
	recoveryHash, err := bcrypt.GenerateFromPassword([]byte(recovery), 8)
	if err != nil {
		return nil, nil, "", err
	}
	result := &action.MethodData{Recovery: recovery}
	var hashes []string
	seen := map[string]bool{}
	for len(result.Backup) < 5 {
		if err := ctx.Err(); err != nil {
			return nil, nil, "", err
		}
		code, err := random.Generate(alphabet, 6)
		if err != nil {
			return nil, nil, "", err
		}
		if seen[code] {
			continue
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(code), 8)
		if err != nil {
			return nil, nil, "", err
		}
		seen[code] = true
		hashes = append(hashes, string(hash))
		result.Backup = append(result.Backup, code)
	}
	return result, hashes, string(recoveryHash), nil
}
func (s *Actions) DeleteFactor(ctx context.Context, in action.Input, isTOTP bool) (resp action.Factor) {
	outcome := fault.NoFailure
	var cause error
	event := audit.Event{Action: audit.Define("verification.email.disable")}
	if isTOTP {
		event.Action = audit.Define("verification.totp.disable")
	}
	defer func() {
		resp.Disposition, resp.Cause = outcome, cause
		s.finishAudit(ctx, event, resp.Applied(), outcome)
	}()
	code := in.Code
	if isTOTP {
		code = in.OTP
	}
	fail := func(code action.FactorCode) action.Factor { return action.Factor{Code: code} }
	if in.PasswordHash == "" || code == "" {
		outcome = fault.Rejected
		return fail(action.DisableInvalid)
	}
	a, err := s.Devices.Session(ctx, in.UUID, in.Token)
	if err != nil {
		cause = proof.FromStore(err)
		outcome = fault.Classify(cause)
		return fail(action.DisableSession)
	}
	event.Actor = audit.UUID(a.UUID)
	event.Object = audit.Ref("account", a.UUID)
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		outcome = fault.Rejected
		return fail(action.DisableOriginDenied)
	}
	expected := "email"
	if isTOTP {
		expected = "totp"
	}
	if a.Type != expected {
		outcome = fault.Rejected
		return fail(action.FactorMismatch)
	}
	if s.Passwords != nil {
		err = s.Passwords.Compare(ctx, a.Password, in.PasswordHash)
	} else {
		// Legacy direct construction uses the pre-existing account hash check.
		err = bcrypt.CompareHashAndPassword([]byte(a.Password), []byte(in.PasswordHash))
	}
	if err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			outcome = fault.Rejected
		} else {
			cause = err
			outcome = fault.Classify(cause)
		}
		return fail(action.PasswordMismatch)
	}
	if isTOTP {
		p, err := s.CheckTOTP(ctx, a.UUID, "", code, true, false)
		if err != nil {
			cause = err
			outcome = fault.Classify(cause)
			return fail(action.DisableProofFailed)
		}
		event.Outcome = audit.Unconfirmed
		err = s.Devices.DisableTOTP(ctx, a, in.Token, p, s.Now)
		if err != nil {
			cause = proof.FromStore(err)
			outcome = fault.Classify(cause)
			event.Outcome = audit.WriteFailure(err)
			return fail(action.DisableTOTPWriteFailed)
		}
		return action.Factor{Code: action.TOTPDisabled}
	}
	challenge, err := s.CheckEmail(ctx, true, a.UUID, code, "delete-email-2fa")
	if err != nil {
		cause = err
		outcome = fault.Classify(cause)
		return fail(action.DisableProofFailed)
	}
	event.Outcome = audit.Unconfirmed
	err = s.Devices.DisableEmail(ctx, a, in.Token, challenge, s.Now)
	if err != nil {
		cause = proof.FromStore(err)
		outcome = fault.Classify(cause)
		event.Outcome = audit.WriteFailure(err)
		return fail(action.DisableEmailWriteFailed)
	}
	return action.Factor{Code: action.EmailDisabled}
}
