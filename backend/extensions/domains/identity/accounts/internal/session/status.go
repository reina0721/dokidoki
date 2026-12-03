package session

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/security"
)

func (s *Accounts) EmailExists(ctx context.Context, email string) security.SessionResult {
	if !identifier.Email.MatchString(email) {
		return security.SessionResult{State: security.InvalidEmail}
	}
	ok, err := s.Store.EmailExists(ctx, email)
	if err != nil {
		return security.SessionResult{State: security.EmailReadFailed, Cause: err}
	}
	if ok {
		return security.SessionResult{State: security.EmailPresent}
	}
	return security.SessionResult{State: security.EmailAbsent}
}
func (s *Accounts) Check(ctx context.Context, uid int64, token string) security.SessionResult {
	ok, err := s.Identity.ValidSession(ctx, api.Subject{UID: &uid}, token)
	if err != nil {
		return security.SessionResult{State: security.SessionCheckFailed, Cause: err, HasToken: token != ""}
	}
	if ok {
		return security.SessionResult{State: security.SessionActive}
	}
	if token == "" {
		return security.SessionResult{State: security.TokenMissing}
	}
	return security.SessionResult{State: security.InvalidSession}
}

func (s *Accounts) Logout(ctx context.Context, uuid, token string) security.SessionResult {
	event := audit.Event{Action: audit.Define("accounts.logout"), Outcome: audit.Unchanged}
	defer func() { audit.Emit(ctx, s.Audit, event) }()
	if !admission.AllowOrigin(ctx, s.Admission, admission.Credentials) {
		event.Outcome = audit.Denied
		return security.SessionResult{State: security.LogoutDenied}
	}
	if uuid != "" && token != "" {
		newToken, hint, err := credentials.NewSession(s.Random)
		if err != nil {
			event.Outcome = audit.Failed
			return security.SessionResult{State: security.LogoutRandomFailed, Cause: err}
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
			return security.SessionResult{State: security.LogoutWriteFailed, Cause: err}
		}
	}
	return security.SessionResult{State: security.LoggedOut}
}
