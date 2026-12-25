package http

import (
	"context"
	"errors"
	stdhttp "net/http"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/session"
)

type adminCreateAction interface {
	AdminCreateAccount(context.Context, string, api.AdminCreateInput) api.RegistrationResult
}

type adminSessionOps interface {
	CheckNewAccountRoles(context.Context, access.Principal, []string) error
	GetAccountAccessStatus(context.Context, int64) (api.AccountAccessSnapshot, error)
	AdminResetPassword(context.Context, access.Principal, int64, string) (string, error)
	AdminListSessions(context.Context, int64) ([]api.SessionInfo, error)
	AdminRevokeSession(context.Context, access.Principal, int64, string) (bool, error)
	AdminRevokeAllSessions(context.Context, access.Principal, int64) error
	AdminCancelDeactivation(context.Context, access.Principal, int64) (string, error)
}

func (e endpoints) adminCreateUser(w stdhttp.ResponseWriter, r *stdhttp.Request, actor access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	act, ok := e.actions.RegistrationAction.(adminCreateAction)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	var in AdminCreateUserRequest
	if !e.responder.Decode(w, r, &in) {
		return
	}
	roles := in.Roles
	if len(roles) == 0 {
		roles = []string{"user"}
	}
	if ops, hasOps := e.actions.Sessions.(adminSessionOps); hasOps {
		if err := ops.CheckNewAccountRoles(r.Context(), actor, roles); err != nil {
			if e.writePolicyViolation(w, r, err) {
				return
			}
			e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
			return
		}
	}
	res := act.AdminCreateAccount(r.Context(), actor.AccountID, api.AdminCreateInput{
		Email:    in.Email,
		Username: in.Username,
		Nickname: in.Nickname,
		Password: in.Password,
		Roles:    roles,
	})
	switch res.State {
	case api.AccountRegistered:
		var uid int64
		if res.UID != nil {
			uid = *res.UID
		}
		var nickname string
		if in.Nickname != nil {
			nickname = strings.TrimSpace(*in.Nickname)
		}
		e.responder.Created(w, r, AdminCreatedUserData{
			AccountID: res.AccountID,
			UID:       uid,
			Email:     strings.TrimSpace(in.Email),
			Username:  strings.TrimSpace(in.Username),
			Nickname:  nickname,
			Roles:     roles,
			CreatedAt: formatRFC3339Millis(res.ExpiresAt),
		})
	case api.RegistrationInvalid:
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
	case api.RegistrationPasswordTooLong:
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.password_too_long", map[string]any{"maxBytes": credentials.MaxPasswordBytes})
	case api.RegistrationEmailTaken:
		e.writeError(w, r, stdhttp.StatusConflict, "accounts.email_taken", nil)
	case api.RegistrationUsernameTaken:
		e.writeError(w, r, stdhttp.StatusConflict, "accounts.username_taken", nil)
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

func (e endpoints) adminGetRestriction(w stdhttp.ResponseWriter, r *stdhttp.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	snap, err := ops.GetAccountAccessStatus(r.Context(), uid)
	if api.IsMissing(err) {
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
		return
	}
	if err != nil {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	e.responder.OK(w, r, AccountAccessStatusData{
		AccountID:               snap.AccountID,
		UID:                     snap.UID,
		Email:                   snap.Email,
		Roles:                   snap.Roles,
		RestrictionState:        snap.RestrictionState,
		MutedUntil:              formatOptionalMillis(snap.MutedUntil),
		BannedUntil:             formatOptionalMillis(snap.BannedUntil),
		RestrictionReason:       snap.RestrictionReason,
		RestrictedAt:            formatOptionalMillis(snap.RestrictedAt),
		LifecycleState:          snap.LifecycleState,
		DeactivationRequestedAt: formatOptionalMillis(snap.DeactivationRequestedAt),
		ScheduledDeletionAt:     formatOptionalMillis(snap.ScheduledDeletionAt),
		MemorializedAt:          formatOptionalMillis(snap.MemorializedAt),
		MemorialReason:          snap.MemorialReason,
		MemorialCommentPolicy:   snap.MemorialCommentPolicy,
	})
}

func (e endpoints) adminResetPassword(w stdhttp.ResponseWriter, r *stdhttp.Request, actor access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	var in AdminResetPasswordRequest
	if !e.responder.Decode(w, r, &in) {
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	accountID, err := ops.AdminResetPassword(r.Context(), actor, uid, in.NewPassword)
	if e.writePolicyViolation(w, r, err) {
		return
	}
	switch {
	case err == nil:
		e.responder.OK(w, r, AdminPasswordResetData{
			AccountID:       accountID,
			UID:             uid,
			Reset:           true,
			SessionsRevoked: true,
		})
	case errors.Is(err, session.ErrInvalidPolicyInput):
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
	case errors.Is(err, session.ErrPasswordTooLong):
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.password_too_long", map[string]any{"maxBytes": credentials.MaxPasswordBytes})
	case errors.Is(err, session.ErrAccountMemorialized):
		e.writeError(w, r, stdhttp.StatusForbidden, "accounts.account_memorialized", nil)
	case errors.Is(err, session.ErrAccountAnonymized):
		e.writeError(w, r, stdhttp.StatusConflict, "accounts.invalid_input", nil)
	case errors.Is(err, credentials.ErrPasswordBusy):
		e.writeRateLimited(w, r, 1)
	case api.IsMissing(err):
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
	default:
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
	}
}

func (e endpoints) adminListSessions(w stdhttp.ResponseWriter, r *stdhttp.Request, _ access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	rows, err := ops.AdminListSessions(r.Context(), uid)
	if api.IsMissing(err) {
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
		return
	}
	if err != nil {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	out := make([]ActiveSessionData, 0, len(rows))
	for _, row := range rows {
		out = append(out, ActiveSessionData{
			SessionID:  row.SessionID,
			UserAgent:  row.UserAgent,
			MaskedIP:   row.MaskedIP,
			GeoCountry: row.GeoCountry,
			GeoRegion:  row.GeoRegion,
			GeoCity:    row.GeoCity,
			Trusted:    row.Trusted,
			TrustedAt:  formatOptionalMillis(row.TrustedAt),
			CreatedAt:  formatRFC3339Millis(row.CreatedAt),
			LastSeenAt: formatRFC3339Millis(row.LastSeenAt),
			ExpiresAt:  formatRFC3339Millis(row.ExpiresAt),
			Current:    false,
		})
	}
	e.responder.OK(w, r, out)
}

func (e endpoints) adminRevokeSession(w stdhttp.ResponseWriter, r *stdhttp.Request, actor access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	sid := strings.TrimSpace(r.PathValue("sessionId"))
	if sid == "" {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	revoked, err := ops.AdminRevokeSession(r.Context(), actor, uid, sid)
	if e.writePolicyViolation(w, r, err) {
		return
	}
	if api.IsMissing(err) {
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
		return
	}
	if err != nil {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	if !revoked {
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.session_not_found", nil)
		return
	}
	e.responder.NoContent(w, r)
}

func (e endpoints) adminRevokeAllSessions(w stdhttp.ResponseWriter, r *stdhttp.Request, actor access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	err = ops.AdminRevokeAllSessions(r.Context(), actor, uid)
	if e.writePolicyViolation(w, r, err) {
		return
	}
	if api.IsMissing(err) {
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
		return
	}
	if err != nil {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	e.responder.NoContent(w, r)
}

func (e endpoints) adminCancelDeactivation(w stdhttp.ResponseWriter, r *stdhttp.Request, actor access.Principal) {
	w.Header().Set("Cache-Control", "no-store")
	uid, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("uid")), 10, 64)
	if err != nil || uid <= 0 {
		e.writeError(w, r, stdhttp.StatusUnprocessableEntity, "accounts.invalid_input", nil)
		return
	}
	ops, ok := e.actions.Sessions.(adminSessionOps)
	if !ok {
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
		return
	}
	accountID, err := ops.AdminCancelDeactivation(r.Context(), actor, uid)
	if e.writePolicyViolation(w, r, err) {
		return
	}
	switch {
	case err == nil:
		e.responder.OK(w, r, AdminCancelDeactivationData{
			AccountID:      accountID,
			UID:            uid,
			LifecycleState: access.LifecycleActive,
			Cancelled:      true,
		})
	case errors.Is(err, session.ErrNotDeactivating):
		e.writeError(w, r, stdhttp.StatusConflict, "accounts.not_deactivating", nil)
	case api.IsMissing(err):
		e.writeError(w, r, stdhttp.StatusNotFound, "accounts.account_not_found", nil)
	default:
		e.writeError(w, r, stdhttp.StatusServiceUnavailable, "accounts.service_unavailable", nil)
	}
}
