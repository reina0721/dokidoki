package session

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"golang.org/x/crypto/bcrypt"
)

func (s *Accounts) Login(ctx context.Context, in http.Login) http.Reply {
	if !identifier.Email.MatchString(in.Email) || in.PasswordHash == "" {
		return http.Result(false, "用户登录失败：提交的用户信息不合法").Rejected()
	}
	if !admission.AllowOrigin(ctx, s.Admission, admission.Login) {
		return http.Result(false, "登录失败").Rejected()
	}
	release, allowed := admission.Begin(ctx, s.Admission, admission.Login, admission.Subject{})
	if !allowed {
		return http.Result(false, "登录失败").Rejected()
	}
	defer release()
	record, err := s.Store.ByEmail(ctx, in.Email)
	if fault.Is(err, mongo.ErrNoDocuments) {
		return http.Reply{Message: "用户登录失败：用户未注册或信息异常", Email: in.Email}.Rejected()
	}
	if err != nil {
		return http.Result(false, "用户登录失败，用户登录时程序异常").Failed(err)
	}
	if record.Token == "" || record.Hint == "" || record.UUID == "" || record.UID == nil {
		return http.Result(false, "登录失败，未能获取用户安全信息").Unavailable()
	}
	if err := s.Passwords.Compare(ctx, record.Password, in.PasswordHash); err != nil {
		reply := http.Reply{Message: "登录失败", Email: in.Email, PasswordHint: record.PasswordHint}
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return reply.Rejected()
		}
		return reply.Failed(err)
	}
	factor := "none"
	switch record.Factor {
	case "totp":
		factor = "totp"
		if in.OTP == "" {
			return http.Reply{Message: "登录失败，启用了 TOTP 但用户未提供验证码", Factor: factor}.Rejected()
		}
		if err = s.Proofs.VerifyLoginTOTP(ctx, record.UUID, record.Token, in.OTP); err != nil {
			return http.Reply{Message: "登录失败，TOTP 验证失败：", Factor: factor}.ProofFailed(err)
		}
	case "email":
		factor = "email"
		if in.Code == "" {
			return http.Reply{Message: "登录失败，启用了邮箱验证但用户未提供验证码", Factor: factor}.Rejected()
		}
		if len(in.Code) != 6 {
			return http.Reply{Message: "登录失败，验证码长度错误", Factor: factor}.Rejected()
		}
		if err = s.Proofs.VerifyEmail(ctx, record.EmailLower, in.Code, "login"); err != nil {
			return http.Reply{Message: "登录失败，邮箱验证码验证失败：", Factor: factor}.ProofFailed(err)
		}
	}
	return http.Reply{Success: true, Message: "用户登录成功", Email: in.Email, UID: record.UID, UUID: record.UUID, Token: record.Token, Hint: record.Hint, Factor: factor}
}

func (s *Accounts) EmailExists(ctx context.Context, email string) http.Reply {
	exists := false
	result := http.Reply{Exists: &exists, Message: "查询用户邮箱是否存在时失败：参数不合法"}
	if !identifier.Email.MatchString(email) {
		return result.Rejected()
	}
	found, err := s.Store.EmailExists(ctx, email)
	switch {
	case err == nil && found:
		exists = true
		result.Success = true
		result.Message = "用户邮箱已存在"
	case err == nil:
		result.Success = true
		result.Message = "用户邮箱不存在"
	default:
		result.Message = "邮箱查询失败"
		return result.Failed(err)
	}
	return result
}
func (s *Accounts) Check(ctx context.Context, uid int64, token string) http.Reply {
	ok, err := s.Identity.ValidSession(ctx, api.Subject{UID: &uid}, token)
	ok = ok && err == nil
	msg := "用户校验失败！非法用户！"
	if token == "" {
		msg = "用户校验失败！"
	}
	if ok {
		msg = "用户校验成功"
	}
	reply := http.Reply{Success: ok, Message: msg, TokenOK: &ok}
	if err != nil {
		return reply.Failed(err)
	}
	if !ok {
		return reply.Rejected()
	}
	return reply
}

func (s *Accounts) Logout(ctx context.Context, uuid, token string) http.Reply {
	event := audit.Event{Action: audit.Define("accounts.logout"), Outcome: audit.Unchanged}
	defer func() { audit.Emit(ctx, s.Audit, event) }()
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		event.Outcome = audit.Denied
		return http.Result(false, "登出失败，无法撤销用户凭据，请重试").Rejected()
	}
	if uuid != "" && token != "" {
		newToken, hint, err := credentials.NewSession(s.Random)
		if err != nil {
			event.Outcome = audit.Failed
			return http.Result(false, "登出失败，无法撤销用户凭据，请重试").Failed(err)
		}
		at := clock.Now(s.Clock).UnixMilli()
		event.Outcome = audit.Unconfirmed
		if reporter, ok := s.Store.(interface {
			LogoutMatched(context.Context, string, string, string, string, int64) (bool, error)
		}); ok {
			var matched bool
			matched, err = reporter.LogoutMatched(ctx, uuid, token, newToken, hint, at)
			if matched && err == nil {
				event.Actor = audit.UUID(uuid)
				event.Object = audit.Ref("account", uuid)
				event.Outcome = audit.Succeeded
			} else if err == nil {
				event.Outcome = audit.Unchanged
			}
		} else {
			err = s.Store.Logout(ctx, uuid, token, newToken, hint, at)
		}
		if err != nil {
			event.Outcome = audit.WriteFailure(err)
			return http.Result(false, "登出失败，无法撤销用户凭据，请重试").Failed(err)
		}
	}
	return http.Result(true, "登出成功")
}
