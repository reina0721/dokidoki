package session

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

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
