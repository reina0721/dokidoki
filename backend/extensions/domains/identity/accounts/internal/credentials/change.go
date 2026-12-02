package credentials

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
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

func (s *Accounts) ChangeEmail(ctx context.Context, uuid, token string, in http.EmailChange) (reply http.Reply) {
	event := audit.Event{Action: audit.Define("accounts.email.change")}
	defer func() {
		if reply.Success || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if !identifier.Email.MatchString(in.Old) || !identifier.Email.MatchString(in.New) || in.PasswordHash == "" || in.OldCode == "" || in.NewCode == "" {
		return http.Result(false, "用户邮箱更新失败，请求参数不合法").Rejected()
	}
	record, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return storeFailure("用户邮箱更新失败，用户不合法", err)
	}
	event.Actor = audit.UUID(record.UUID)
	event.Object = audit.Ref("account", record.UUID)
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return http.Result(false, "用户邮箱更新失败，请求参数不合法").Rejected()
	}
	if strings.EqualFold(in.Old, in.New) {
		return http.Result(false, "更新用户邮箱失败，旧邮箱和新邮箱不能相同").Rejected()
	}
	if record.EmailLower != strings.ToLower(in.Old) {
		return http.Result(false, "更新用户邮箱失败，无法找到正确的用户").Rejected()
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.PasswordHash); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return http.Result(false, "更新用户邮箱失败，用户密码不正确").Rejected()
		}
		return http.Result(false, "更新用户邮箱失败，用户密码不正确").Failed(err)
	}
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.OldCode, "update-email"); err != nil {
		return http.Result(false, "更新用户邮箱失败，用户验证失败：").ProofFailed(err)
	}
	if err = s.Proofs.VerifyEmail(ctx, strings.ToLower(in.New), in.NewCode, "update-email"); err != nil {
		return http.Result(false, "更新用户邮箱失败，新邮箱验证码验证失败：").ProofFailed(err)
	}
	event.Outcome = audit.Unconfirmed
	if err = s.Store.SetEmail(ctx, record, in.New, clock.Now(s.Clock).UnixMilli()); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return storeFailure("用户邮箱更新失败，更新用户身份时出错", err)
	}
	return http.Result(true, "用户邮箱更新成功")
}
func (s *Accounts) ChangePassword(ctx context.Context, uuid, token string, in http.PasswordChange) (reply http.Reply) {
	event := audit.Event{Action: audit.Define("accounts.password.change")}
	defer func() {
		if reply.Success || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if in.Old == "" || in.New == "" || len(in.Code) != 6 {
		return http.Result(false, "修改密码失败，参数不合法！").Rejected()
	}
	account, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return storeFailure("修改密码失败，用户验证未通过！", err)
	}
	event.Actor = audit.UUID(account.UUID)
	event.Object = audit.Ref("account", account.UUID)
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return http.Result(false, "修改密码失败，参数不合法！").Rejected()
	}
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return http.Result(false, "修改密码时出错，更新密码失败").Failed(err)
	}
	defer releaseHash()
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.Code, "update-password"); err != nil {
		return http.Result(false, "修改密码失败，2FA 验证未通过：").ProofFailed(err)
	}
	if err := passwords.Compare(ctx, account.Password, in.Old); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return http.Result(false, "修改密码失败，旧密码不正确").Rejected()
		}
		return http.Result(false, "修改密码失败，旧密码不正确").Failed(err)
	}
	event.Outcome = audit.Unconfirmed
	if err = s.rotatePassword(ctx, passwords, account, in.New); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return storeFailure("修改密码时出错，更新密码失败", err)
	}
	return http.Result(true, "密码已更新！")
}

func (s *Accounts) RecoverPassword(ctx context.Context, in http.PasswordRecovery) (reply http.Reply) {
	event := audit.Event{Action: audit.Define("accounts.password.recover")}
	defer func() {
		if reply.Success || event.Outcome != audit.Unconfirmed {
			event.Outcome = reply.AuditOutcome()
		}
		audit.Emit(ctx, s.Audit, event)
	}()
	if in.Email == "" || in.New == "" || len(in.Code) != 6 {
		return http.Result(false, "找回密码失败，参数不合法！").Rejected()
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		return http.Result(false, "找回密码失败，参数不合法！").Rejected()
	}
	account, lookup := s.Store.ByEmail(ctx, in.Email)
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		return http.Result(false, "找回密码失败，更新密码失败").Failed(err)
	}
	defer releaseHash()
	if err := s.Proofs.VerifyEmail(ctx, strings.ToLower(in.Email), in.Code, "forgot-password"); err != nil {
		return http.Result(false, "找回密码时出错，验证失败：").ProofFailed(err)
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
		return storeFailure("找回密码失败，更新密码失败", lookup)
	}
	return http.Result(true, "找回密码成功，密码已更新！")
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

func storeFailure(message string, err error) http.Reply {
	reply := http.Result(false, message)
	if fault.Is(err, mongo.ErrNoDocuments) {
		return reply.Rejected()
	}
	return reply.Failed(err)
}
