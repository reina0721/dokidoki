package credentials

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"golang.org/x/crypto/bcrypt"
	"strings"
	"time"
)

type Proofs interface {
	VerifyAccount(context.Context, string, string, string, string) error
	VerifyEmail(context.Context, string, string, string) error
}
type Accounts struct {
	Store  api.CredentialStore
	Proofs Proofs
}

func (s *Accounts) ChangeEmail(ctx context.Context, uuid, token string, in http.EmailChange) http.Reply {
	if !identifier.Email.MatchString(in.Old) || !identifier.Email.MatchString(in.New) || in.PasswordHash == "" || in.OldCode == "" || in.NewCode == "" {
		return http.Result(false, "用户邮箱更新失败，请求参数不合法")
	}
	record, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return http.Result(false, "用户邮箱更新失败，用户不合法")
	}
	if strings.EqualFold(in.Old, in.New) {
		return http.Result(false, "更新用户邮箱失败，旧邮箱和新邮箱不能相同")
	}
	if record.EmailLower != strings.ToLower(in.Old) {
		return http.Result(false, "更新用户邮箱失败，无法找到正确的用户")
	}
	if bcrypt.CompareHashAndPassword([]byte(record.Password), PasswordBytes(in.PasswordHash)) != nil {
		return http.Result(false, "更新用户邮箱失败，用户密码不正确")
	}
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.OldCode, "update-email"); err != nil {
		return http.Result(false, "更新用户邮箱失败，用户验证失败："+err.Error())
	}
	if err = s.Proofs.VerifyEmail(ctx, strings.ToLower(in.New), in.NewCode, "update-email"); err != nil {
		return http.Result(false, "更新用户邮箱失败，新邮箱验证码验证失败："+err.Error())
	}
	if err = s.Store.SetEmail(ctx, record, in.New, time.Now().UnixMilli()); err != nil {
		return http.Result(false, "用户邮箱更新失败，更新用户身份时出错")
	}
	return http.Result(true, "用户邮箱更新成功")
}
func (s *Accounts) ChangePassword(ctx context.Context, uuid, token string, in http.PasswordChange) http.Reply {
	if in.Old == "" || in.New == "" || len(in.Code) != 6 {
		return http.Result(false, "修改密码失败，参数不合法！")
	}
	account, err := s.Store.BySession(ctx, uuid, token)
	if err != nil {
		return http.Result(false, "修改密码失败，用户验证未通过！")
	}
	if err = s.Proofs.VerifyAccount(ctx, uuid, token, in.Code, "update-password"); err != nil {
		return http.Result(false, "修改密码失败，2FA 验证未通过："+err.Error())
	}
	if bcrypt.CompareHashAndPassword([]byte(account.Password), PasswordBytes(in.Old)) != nil {
		return http.Result(false, "修改密码失败，旧密码不正确")
	}
	if err = s.rotatePassword(ctx, account, in.New); err != nil {
		return http.Result(false, "修改密码时出错，更新密码失败")
	}
	return http.Result(true, "密码已更新！")
}

func (s *Accounts) RecoverPassword(ctx context.Context, in http.PasswordRecovery) http.Reply {
	if in.Email == "" || in.New == "" || len(in.Code) != 6 {
		return http.Result(false, "找回密码失败，参数不合法！")
	}
	account, lookup := s.Store.ByEmail(ctx, in.Email)
	if err := s.Proofs.VerifyEmail(ctx, strings.ToLower(in.Email), in.Code, "forgot-password"); err != nil {
		return http.Result(false, "找回密码时出错，验证失败："+err.Error())
	}
	if lookup != nil || s.rotatePassword(ctx, account, in.New) != nil {
		return http.Result(false, "找回密码失败，更新密码失败")
	}
	return http.Result(true, "找回密码成功，密码已更新！")
}

func (s *Accounts) rotatePassword(ctx context.Context, account api.Credentials, newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword(PasswordBytes(newPassword), 8)
	if err != nil {
		return err
	}
	return s.Store.SetPassword(ctx, account, string(hash), Token(), Token(), time.Now().UnixMilli())
}
