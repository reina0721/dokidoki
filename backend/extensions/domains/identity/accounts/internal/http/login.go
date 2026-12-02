package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	stdhttp "net/http"
	"strconv"
)

type RegistrationAction = api.Registration
type Sessions interface {
	Login(context.Context, Login) Reply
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
		reply := e.actions.Login(r.Context(), in)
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
