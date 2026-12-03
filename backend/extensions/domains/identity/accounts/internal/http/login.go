package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
	stdhttp "net/http"
	"strconv"
)

type RegistrationAction = api.Registration
type Sessions interface {
	Login(context.Context, signin.Input) signin.Result
	EmailExists(context.Context, string) Reply
	Check(context.Context, int64, string) Reply
	Logout(context.Context, string, string) Reply
}
type Changes interface {
	ChangeEmail(context.Context, string, string, EmailChange) Reply
	ChangePassword(context.Context, string, string, PasswordChange) Reply
	RecoverPassword(context.Context, PasswordRecovery) Reply
}
type Actions struct {
	RegistrationAction
	Sessions
	Changes
}
type endpoints struct {
	actions Actions
	cookies CookiePolicy
	web     JSON
}

func Register(routes transport.Routes, s Actions, cookies CookiePolicy, web JSON) error {
	e := endpoints{s, cookies, web}
	for _, r := range []struct {
		method, path string
		handle       stdhttp.HandlerFunc
	}{{"POST", "/user/registering", e.register()}, {"POST", "/user/login", e.login()}, {"GET", "/user/existsCheck", e.exists()}, {"POST", "/user/update/email", e.email()}, {"GET", "/user/check", e.check()}, {"GET", "/user/logout", e.logout()}, {"POST", "/user/update/password", e.password()}, {"POST", "/user/forgot/password", e.recover()}} {
		id := r.method + " " + r.path
		if err := routes.AddRoute(transport.Route{ID: id, Method: r.method, Path: r.path, OperationOwner: "accounts", OperationName: id, Handle: r.handle}); err != nil {
			return err
		}
	}
	return nil
}
func (e endpoints) login() stdhttp.HandlerFunc {
	return accountBody(e.web, func(w stdhttp.ResponseWriter, r *stdhttp.Request, in Login) Reply {
		result := e.actions.Login(r.Context(), signin.Input{Email: in.Email, PasswordHash: in.PasswordHash, OTP: in.OTP, Code: in.Code})
		reply := loginReply(result)
		if reply.Success {
			e.cookies.Write(w, Cookies{UID: strconv.FormatInt(*reply.UID, 10), UUID: reply.UUID, Token: reply.Token, Email: reply.Email, BootstrapHint: reply.Hint})
		}
		return reply
	})
}

func (e endpoints) exists() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		writeReply(r.Context(), e.web, w, e.actions.EmailExists(r.Context(), r.URL.Query().Get("email")))
	}
}

func (e endpoints) check() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		c := e.cookies.Read(r)
		writeReply(r.Context(), e.web, w, e.actions.Check(r.Context(), accountCookieUID(e.cookies, c), c.Token))
	}
}

func (e endpoints) logout() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		c := e.cookies.Read(r)
		reply := e.actions.Logout(r.Context(), c.UUID, c.Token)
		if reply.Success {
			e.cookies.Clear(w)
		}
		writeReply(r.Context(), e.web, w, reply)
	}
}

func loginReply(r signin.Result) Reply {
	switch r.Decision {
	case signin.Authenticated:
		return Reply{Success: true, Message: "用户登录成功", Email: r.Email, UID: r.UID, UUID: r.UUID, Token: r.Token, Hint: r.Hint, Factor: r.Factor}
	case signin.InvalidInput:
		return Result(false, "用户登录失败：提交的用户信息不合法").Rejected()
	case signin.OriginDenied, signin.CapacityDenied:
		return Result(false, "登录失败").Rejected()
	case signin.AccountMissing:
		return Reply{Message: "用户登录失败：用户未注册或信息异常", Email: r.Email}.Rejected()
	case signin.AccountReadFailed:
		return Result(false, "用户登录失败，用户登录时程序异常").Failed(r.Cause)
	case signin.CredentialsIncomplete:
		return Result(false, "登录失败，未能获取用户安全信息").Unavailable()
	case signin.PasswordMismatch:
		return Reply{Message: "登录失败", Email: r.Email, PasswordHint: r.PasswordHint}.Rejected()
	case signin.PasswordCheckFailed:
		return Reply{Message: "登录失败", Email: r.Email, PasswordHint: r.PasswordHint}.Failed(r.Cause)
	case signin.TOTPRequired:
		return Reply{Message: "登录失败，启用了 TOTP 但用户未提供验证码", Factor: r.Factor}.Rejected()
	case signin.TOTPFailed:
		return Reply{Message: "登录失败，TOTP 验证失败：", Factor: r.Factor}.ProofFailed(r.Cause)
	case signin.EmailCodeRequired:
		return Reply{Message: "登录失败，启用了邮箱验证但用户未提供验证码", Factor: r.Factor}.Rejected()
	case signin.EmailCodeMalformed:
		return Reply{Message: "登录失败，验证码长度错误", Factor: r.Factor}.Rejected()
	case signin.EmailProofFailed:
		return Reply{Message: "登录失败，邮箱验证码验证失败：", Factor: r.Factor}.ProofFailed(r.Cause)
	default:
		return Result(false, "用户登录失败，用户登录时程序异常").Unavailable()
	}
}
