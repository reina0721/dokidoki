package session

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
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

func (s *Accounts) Logout(ctx context.Context, principal access.Principal) security.SessionResult {
	event := audit.Event{
		Action:  audit.Define("accounts.logout"),
		Actor:   audit.UUID(principal.AccountID),
		Object:  audit.Ref("account", principal.AccountID),
		Outcome: audit.Unchanged,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()
	if principal.SessionID != "" {
		at := clock.Now(s.Clock).UnixMilli()
		event.Outcome = audit.Unconfirmed
		if err := s.Store.RevokeSession(ctx, principal.SessionID, at); err != nil {
			event.Outcome = audit.WriteFailure(err)
			return security.SessionResult{State: security.LogoutWriteFailed, Cause: err}
		}
		event.Outcome = audit.Succeeded
	}
	return security.SessionResult{State: security.LoggedOut}
}
