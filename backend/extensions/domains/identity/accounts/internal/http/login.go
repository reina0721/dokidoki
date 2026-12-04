package http

import (
	"context"
	stdhttp "net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/signin"
)

type RegistrationAction = api.Registration

type Sessions interface {
	Login(context.Context, signin.Input) signin.Result
	EmailExists(context.Context, string) security.SessionResult
	Logout(context.Context, access.Principal) security.SessionResult
}

type Changes interface {
	ChangeEmail(context.Context, string, security.EmailChange) security.Change
	ChangePassword(context.Context, string, string, security.PasswordChange) security.Change
	RecoverPassword(context.Context, security.PasswordRecovery) security.Change
}

type Actions struct {
	RegistrationAction
	Sessions
	Changes
}

type endpoints struct {
	actions   Actions
	guard     Guard
	cookies   CookiePolicy
	responder transport.Responder
}

func Register(routes transport.Routes, s Actions, guard Guard, cookies CookiePolicy, responder transport.Responder) error {
	e := endpoints{actions: s, guard: guard, cookies: cookies, responder: responder}
	for _, r := range []struct {
		method, path string
		handle       stdhttp.HandlerFunc
	}{
		{"POST", "/api/v1/auth/register", e.register()},
		{"POST", "/api/v1/auth/login", e.login()},
		{"POST", "/api/v1/auth/logout", guard.RequireSession(e.logout)},
		{"GET", "/api/v1/auth/session", guard.Optional(e.sessionStatus)},
		{"GET", "/api/v1/accounts/availability", e.availability()},
		{"PATCH", "/api/v1/me/email", guard.RequireSession(e.changeEmail)},
		{"PATCH", "/api/v1/me/password", guard.RequireSession(e.changePassword)},
		{"POST", "/api/v1/auth/password-reset", e.passwordReset()},
	} {
		id := r.method + " " + r.path
		if err := routes.AddRoute(transport.Route{
			ID:             id,
			Method:         r.method,
			Path:           r.path,
			OperationOwner: "accounts",
			OperationName:  id,
			Handle:         r.handle,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (e endpoints) login() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		var in LoginRequest
		if !e.responder.Decode(w, r, &in) {
			return
		}
		res := e.actions.Login(r.Context(), signin.Input{
			Email:     in.Email,
			Password:  in.Password,
			OTP:       in.TOTPCode,
			Code:      in.VerificationCode,
			UserAgent: r.UserAgent(),
		})
		switch res.Decision {
		case signin.Authenticated:
			w.Header().Set("Cache-Control", "no-store")
			if e.cookies != nil {
				e.cookies.SetSession(w, res.Token, session.DefaultSessionTTL)
			}
			var uid int64
			if res.UID != nil {
				uid = *res.UID
			}
			e.responder.OK(w, r, AuthSessionData{
				AccountID: res.AccountID,
				UID:       uid,
				SessionID: res.SessionID,
				Factor:    res.Factor,
				ExpiresAt: formatRFC3339Millis(res.ExpiresAt),
			})
		case signin.InvalidInput:
			e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		case signin.PasswordTooLong:
			e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.password_too_long", map[string]any{"maxBytes": credentials.MaxPasswordBytes})
		case signin.OriginDenied:
			e.writeError(w, r, stdhttp.StatusForbidden, "accounts.origin_denied", nil)
		case signin.CapacityDenied:
			e.writeError(w, r, stdhttp.StatusTooManyRequests, "accounts.rate_limited", nil)
		case signin.AccountMissing, signin.PasswordMismatch:
			e.writeError(w, r, stdhttp.StatusUnauthorized, "accounts.invalid_credentials", nil)
		case signin.TOTPRequired:
			e.writeError(w, r, stdhttp.StatusUnauthorized, "accounts.totp_required", nil)
		case signin.TOTPFailed:
			e.writeError(w, r, stdhttp.StatusUnauthorized, "accounts.totp_invalid", nil)
		case signin.EmailCodeRequired:
			e.writeError(w, r, stdhttp.StatusUnauthorized, "accounts.email_code_required", nil)
		case signin.EmailCodeMalformed, signin.EmailProofFailed:
			e.writeError(w, r, stdhttp.StatusUnauthorized, "accounts.email_code_invalid", nil)
		default:
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		}
	}
}

func (e endpoints) availability() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		email := r.URL.Query().Get("email")
		res := e.actions.EmailExists(r.Context(), email)
		switch res.State {
		case security.EmailPresent:
			e.responder.OK(w, r, AvailabilityData{Email: email, Available: false})
		case security.EmailAbsent:
			e.responder.OK(w, r, AvailabilityData{Email: email, Available: true})
		case security.InvalidEmail:
			e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		default:
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		}
	}
}

func (e endpoints) sessionStatus(w stdhttp.ResponseWriter, r *stdhttp.Request, principal *access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	if principal == nil {
		e.responder.OK(w, r, SessionStatusData{Authenticated: false})
		return
	}
	uid := principal.UID
	e.responder.OK(w, r, SessionStatusData{
		Authenticated: true,
		AccountID:     principal.AccountID,
		UID:           &uid,
		SessionID:     principal.SessionID,
		AuthMethod:    string(principal.AuthMethod),
	})
}

func (e endpoints) logout(w stdhttp.ResponseWriter, r *stdhttp.Request, principal access.Principal) {
	res := e.actions.Logout(r.Context(), principal)
	if res.State != security.LoggedOut {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if e.cookies != nil {
		e.cookies.ClearSession(w)
	}
	e.responder.NoContent(w, r)
}
