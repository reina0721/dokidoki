package registration

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

type Invitations interface {
	Available(context.Context, string) (bool, error)
	Claim(context.Context, string, int64, string, int64) (bool, error)
}
type Profiles interface {
	NormalizeUsername(string) string
	Seed(context.Context, string, int64, string, *string, int64) error
}
type Proof interface {
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Clock       clock.Source
	Random      entropy.Generator
	Admission   admission.Policy
	Passwords   *credentials.Passwords
	Audit       audit.Recorder
	Store       api.CredentialStore
	Invitations Invitations
	Profiles    Profiles
	Proofs      Proof
	Tx          transaction.Transactor
}

func (s *Accounts) Register(ctx context.Context, in api.RegistrationInput) api.RegistrationResult {
	// RegistrationResult is also a public, non-HTTP use-case contract.
	event := audit.Event{Action: audit.Define("accounts.register")}
	fail := func(message string, outcome transport.Result) api.RegistrationResult {
		transport.ReportResult(ctx, outcome)
		if event.Outcome == "" {
			event.Outcome = audit.Failed
		}
		if outcome == transport.BusinessFailure {
			event.Outcome = audit.Denied
		}
		audit.Emit(ctx, s.Audit, event)
		return api.RegistrationResult{Message: message}
	}
	name := s.Profiles.NormalizeUsername(in.Username)
	if !identifier.Email.MatchString(in.Email) || in.PasswordHash == "" || in.VerificationCode == "" || name == "" {
		return fail("用户注册失败：提交的用户信息不合法", transport.BusinessFailure)
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Register) {
		return fail("用户注册失败：提交的用户信息不合法", transport.BusinessFailure)
	}
	release, allowed := admission.Begin(ctx, s.Admission, admission.Register, admission.Subject{})
	if !allowed {
		return fail("用户注册失败：提交的用户信息不合法", transport.BusinessFailure)
	}
	defer release()
	available, checkErr := s.Invitations.Available(ctx, in.InvitationCode)
	if checkErr != nil {
		return fail("用户注册失败：未提供邀请码或邀请码无效", transport.Failure(checkErr))
	}
	if !available {
		return fail("用户注册失败：未提供邀请码或邀请码无效", transport.BusinessFailure)
	}
	exists, err := s.Store.EmailExists(ctx, in.Email)
	if exists {
		return fail("用户注册失败：用户邮箱重复", transport.BusinessFailure)
	}
	if err != nil {
		return fail("用户注册失败：用户邮箱查重时出现异常", transport.Failure(err))
	}
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return fail("用户注册失败：无法保存用户资料", transport.Failure(err))
	}
	defer releaseHash()
	if err = s.Proofs.VerifyEmail(ctx, strings.ToLower(in.Email), in.VerificationCode, "registration"); err != nil {
		return fail("用户注册失败：用户邮箱查重时出现异常："+http.ProofFailureText, transport.Failure(err))
	}
	hash, err := passwords.Hash(ctx, in.PasswordHash)
	if err != nil {
		return fail("用户注册失败：无法保存用户资料", transport.Failure(err))
	}
	now := clock.Now(s.Clock).UnixMilli()
	uuid, err := credentials.NewID(s.Random, 24)
	if err != nil {
		return fail("用户注册失败：无法保存用户资料", transport.Failure(err))
	}
	token, hint, err := credentials.NewSession(s.Random)
	if err != nil {
		return fail("用户注册失败：无法保存用户资料", transport.Failure(err))
	}
	record := api.Credentials{UUID: uuid, Email: in.Email, EmailLower: strings.ToLower(in.Email), Password: hash, PasswordHint: in.PasswordHint,
		Token: token, Hint: hint, Roles: []string{"user"}, Factor: "none", Created: now, Edited: now, PasswordUpdated: now}
	// The generated ID identifies this attempt even when commit acknowledgement is lost.
	event.Object = audit.Ref("account", record.UUID)
	uid, err := s.Persist(ctx, record, name, in.Nickname, in.InvitationCode)
	if fault.Is(err, ErrInvitationUnavailable) {
		return fail("用户注册失败：未提供邀请码或邀请码无效", transport.BusinessFailure)
	}
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return fail("用户注册失败：无法保存用户资料", transport.Failure(err))
	}
	event.Outcome = audit.Succeeded
	audit.Emit(ctx, s.Audit, event)
	return api.RegistrationResult{Success: true, Message: "用户注册成功", UID: &uid, UUID: record.UUID, Token: record.Token}
}
