package credentials

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

type Proofs interface {
	VerifyAccount(context.Context, string, string, string, string) error
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Clock     clock.Source
	Random    entropy.Generator
	Admission admission.Policy
	Passwords *Passwords
	Audit     audit.Recorder
	Store     api.CredentialStore
	Proofs    Proofs
}

func (s *Accounts) ChangeEmail(ctx context.Context, uuid, token string, in security.EmailChange) (reply security.Change) {
	event := audit.Event{Action: audit.Define("accounts.email.change")}
	defer func() {
		if reply.Disposition == fault.NoFailure && reply.Cause != nil {
			reply.Disposition = fault.Classify(reply.Cause)
		}
		if reply.Committed() || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if !identifier.Email.MatchString(in.Old) || !identifier.Email.MatchString(in.New) || in.PasswordHash == "" || in.OldCode == "" || in.NewCode == "" {
		return security.Change{Code: security.InvalidEmailChange, Disposition: fault.Rejected}
	}
	record, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return storeFailure(security.EmailSessionUnavailable, err)
	}
	event.Actor = audit.UUID(record.UUID)
	event.Object = audit.Ref("account", record.UUID)
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return security.Change{Code: security.EmailOriginDenied, Disposition: fault.Rejected}
	}
	if strings.EqualFold(in.Old, in.New) {
		return security.Change{Code: security.EmailUnchanged, Disposition: fault.Rejected}
	}
	if record.EmailLower != strings.ToLower(in.Old) {
		return security.Change{Code: security.OldEmailMismatch, Disposition: fault.Rejected}
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.PasswordHash); err != nil {
		if fault.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return security.Change{Code: security.EmailPasswordMismatch, Disposition: fault.Rejected}
		}
		return security.Change{Code: security.EmailPasswordCheckFailed, Cause: err}
	}
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.OldCode, "update-email"); err != nil {
		return security.Change{Code: security.OldEmailProofFailed, Cause: err}
	}
	if err = s.Proofs.VerifyEmail(ctx, strings.ToLower(in.New), in.NewCode, "update-email"); err != nil {
		return security.Change{Code: security.NewEmailProofFailed, Cause: err}
	}
	event.Outcome = audit.Unconfirmed
	if err = s.Store.SetEmail(ctx, record, in.New, clock.Now(s.Clock).UnixMilli()); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return storeFailure(security.EmailWriteFailed, err)
	}
	return security.Change{Code: security.EmailChanged}
}
func (s *Accounts) ChangePassword(ctx context.Context, uuid, token string, in security.PasswordChange) (reply security.Change) {
	event := audit.Event{Action: audit.Define("accounts.password.change")}
	defer func() {
		if reply.Disposition == fault.NoFailure && reply.Cause != nil {
			reply.Disposition = fault.Classify(reply.Cause)
		}
		if reply.Committed() || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if in.Old == "" || in.New == "" || len(in.Code) != 6 {
		return security.Change{Code: security.InvalidPasswordChange, Disposition: fault.Rejected}
	}
	account, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return storeFailure(security.PasswordSessionUnavailable, err)
	}
	event.Actor = audit.UUID(account.UUID)
	event.Object = audit.Ref("account", account.UUID)
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return security.Change{Code: security.PasswordOriginDenied, Disposition: fault.Rejected}
	}
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return security.Change{Code: security.PasswordHashBusy, Cause: err}
	}
	defer releaseHash()
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.Code, "update-password"); err != nil {
		return security.Change{Code: security.PasswordProofFailed, Cause: err}
	}
	if err := passwords.Compare(ctx, account.Password, in.Old); err != nil {
		if fault.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return security.Change{Code: security.OldPasswordMismatch, Disposition: fault.Rejected}
		}
		return security.Change{Code: security.OldPasswordCheckFailed, Cause: err}
	}
	event.Outcome = audit.Unconfirmed
	if err = s.rotatePassword(ctx, passwords, account, in.New); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return storeFailure(security.PasswordWriteFailed, err)
	}
	return security.Change{Code: security.PasswordChanged}
}

func (s *Accounts) RecoverPassword(ctx context.Context, in security.PasswordRecovery) (reply security.Change) {
	event := audit.Event{Action: audit.Define("accounts.password.recover")}
	defer func() {
		if reply.Disposition == fault.NoFailure && reply.Cause != nil {
			reply.Disposition = fault.Classify(reply.Cause)
		}
		if reply.Committed() || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if in.Email == "" || in.New == "" || len(in.Code) != 6 {
		return security.Change{Code: security.InvalidRecovery, Disposition: fault.Rejected}
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return security.Change{Code: security.RecoveryOriginDenied, Disposition: fault.Rejected}
	}
	account, lookup := s.Store.ByEmail(ctx, in.Email)
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return security.Change{Code: security.RecoveryHashBusy, Cause: err}
	}
	defer releaseHash()
	if err := s.Proofs.VerifyEmail(ctx, strings.ToLower(in.Email), in.Code, "forgot-password"); err != nil {
		return security.Change{Code: security.RecoveryProofFailed, Cause: err}
	}
	if lookup == nil {
		event.Actor = audit.UUID(account.UUID)
		event.Object = audit.Ref("account", account.UUID)
		event.Outcome = audit.Unconfirmed
		lookup = s.rotatePassword(ctx, passwords, account, in.New)
		if lookup != nil {
			event.Outcome = audit.WriteFailure(lookup)
		}
	}
	if lookup != nil {
		return storeFailure(security.RecoveryWriteFailed, lookup)
	}
	return security.Change{Code: security.PasswordRecovered}
}

func (s *Accounts) rotatePassword(ctx context.Context, passwords *Passwords, account api.Credentials, newPassword string) error {
	hash, err := passwords.Hash(ctx, newPassword)
	if err != nil {
		return err
	}
	token, hint, err := NewSession(s.Random)
	if err != nil {
		return err
	}
	return s.Store.SetPassword(ctx, account, hash, token, hint, clock.Now(s.Clock).UnixMilli())
}

func storeFailure(code security.ChangeCode, err error) security.Change {
	r := security.Change{Code: code, Cause: err}
	if fault.Is(err, mongo.ErrNoDocuments) {
		r.Disposition = fault.Rejected
	}
	return r
}
