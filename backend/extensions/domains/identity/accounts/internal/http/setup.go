package http

import (
	"context"
	"errors"
	stdhttp "net/http"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
)

type setupAction interface {
	SetupStatus(context.Context) (bool, error)
	InitializeAdmin(context.Context, api.SetupInput) api.RegistrationResult
}

func (e endpoints) setupStatus() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		w.Header().Set("Cache-Control", "no-store")
		act, ok := e.actions.RegistrationAction.(setupAction)
		if !ok {
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
			return
		}
		initialized, err := act.SetupStatus(r.Context())
		if err != nil {
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
			return
		}
		e.responder.OK(w, r, SetupStatusData{Initialized: initialized})
	}
}

func (e endpoints) initializeSetup() stdhttp.HandlerFunc {
	return func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		w.Header().Set("Cache-Control", "no-store")
		act, ok := e.actions.RegistrationAction.(setupAction)
		if !ok {
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
			return
		}
		var in SetupInitializeRequest
		if !e.responder.Decode(w, r, &in) {
			return
		}
		meta := extractSessionMeta(r, e.actions.PeerExtractor, e.actions.GeoIP, in.DeviceFingerprint)
		res := act.InitializeAdmin(r.Context(), api.SetupInput{
			Email:       in.Email,
			Username:    in.Username,
			Password:    in.Password,
			Nickname:    in.Nickname,
			UserAgent:   r.UserAgent(),
			SessionMeta: meta,
		})
		switch res.State {
		case api.AccountRegistered:
			if e.cookies != nil {
				e.cookies.SetSession(w, res.Token, session.DefaultSessionTTL)
			}
			var uid int64
			if res.UID != nil {
				uid = *res.UID
			}
			e.responder.Created(w, r, AuthSessionData{
				AccountID: res.AccountID,
				UID:       uid,
				SessionID: res.SessionID,
				ExpiresAt: formatRFC3339Millis(res.ExpiresAt),
			})
		case api.SetupAlreadyInitialized:
			e.writeError(w, r, stdhttp.StatusConflict, "accounts.already_initialized", nil)
		case api.RegistrationInvalid:
			e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		case api.RegistrationPasswordTooLong:
			e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.password_too_long", map[string]any{"maxBytes": credentials.MaxPasswordBytes})
		case api.RegistrationOriginDenied:
			e.writeError(w, r, stdhttp.StatusForbidden, "accounts.origin_denied", nil)
		case api.RegistrationBusy:
			e.writeRateLimited(w, r, res.RetryAfterSeconds)
		case api.HashReservationFailed:
			if errors.Is(res.Cause, credentials.ErrPasswordBusy) {
				e.writeRateLimited(w, r, res.RetryAfterSeconds)
			} else {
				e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
			}
		default:
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		}
	}
}
