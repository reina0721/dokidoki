package session

import (
	"context"
	"errors"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/access"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/credentials"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/lifecycle"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/policy"
)

var (
	ErrNotDeactivating     = errors.New("account is not deactivating")
	ErrAccountAnonymized   = errors.New("account is anonymized")
	ErrAccountMemorialized = errors.New("account is memorialized")
	ErrPasswordTooLong     = errors.New("password exceeds maximum bytes")
)

type accessSnapshotLookup interface {
	GetAccountAccessSnapshotByUID(ctx context.Context, uid int64, now int64) (api.AccountAccessSnapshot, error)
}

// CheckNewAccountRoles verifies actor privilege hierarchy before creating an account with elevated roles.
func (s *Accounts) CheckNewAccountRoles(ctx context.Context, actor access.Principal, roles []string) error {
	v, err := s.effectivePolicy().CheckNewAccountRoles(ctx, actor.AccountID, roles)
	if err != nil {
		return err
	}
	if v != "" {
		return policy.ViolationError{Code: v}
	}
	return nil
}

// GetAccountAccessStatus returns the authoritative restriction and lifecycle snapshot for uid.
func (s *Accounts) GetAccountAccessStatus(ctx context.Context, uid int64) (api.AccountAccessSnapshot, error) {
	if uid <= 0 {
		return api.AccountAccessSnapshot{}, ErrInvalidPolicyInput
	}
	now := clock.Now(s.Clock).UnixMilli()
	if snapLookup, ok := s.Store.(accessSnapshotLookup); ok {
		return snapLookup.GetAccountAccessSnapshotByUID(ctx, uid, now)
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		return api.AccountAccessSnapshot{}, errors.New("uid lookup unavailable")
	}
	cred, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		return api.AccountAccessSnapshot{}, err
	}
	rState := "active"
	if cred.IsBanned(now) {
		rState = "banned"
	} else if cred.IsMuted(now) {
		rState = "muted"
	}
	return api.AccountAccessSnapshot{
		AccountID:               cred.UUID,
		UID:                     uid,
		Email:                   cred.Email,
		Roles:                   cred.Roles,
		RestrictionState:        rState,
		MutedUntil:              cred.MutedUntil,
		BannedUntil:             cred.BannedUntil,
		RestrictionReason:       cred.RestrictionReason,
		RestrictedAt:            cred.RestrictedAt,
		LifecycleState:          cred.EffectiveLifecycleState(),
		DeactivationRequestedAt: cred.DeactivationRequestedAt,
		ScheduledDeletionAt:     cred.ScheduledDeletionAt,
		MemorializedAt:          cred.MemorializedAt,
		MemorialReason:          cred.MemorialReason,
		MemorialCommentPolicy:   cred.MemorialCommentPolicy,
	}, nil
}

// AdminResetPassword rotates a user's password on behalf of an elevated administrator,
// immediately revoking all active sessions, refresh tokens, and PATs via revocation hooks.
func (s *Accounts) AdminResetPassword(ctx context.Context, actor access.Principal, uid int64, newPassword string) (string, error) {
	event := audit.Event{
		Action:  audit.Define("accounts.admin.password_reset"),
		Actor:   audit.UUID(actor.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Unconfirmed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	if uid <= 0 || len(newPassword) < 8 {
		event.Outcome = audit.Denied
		return "", ErrInvalidPolicyInput
	}
	if len(newPassword) > credentials.MaxPasswordBytes {
		event.Outcome = audit.Denied
		return "", ErrPasswordTooLong
	}
	if v, pErr := s.effectivePolicy().CheckTargetAction(ctx, actor.AccountID, uid, policy.ActionPasswordReset); pErr != nil {
		event.Outcome = audit.Failed
		return "", pErr
	} else if v != "" {
		event.Outcome = audit.Denied
		return "", policy.ViolationError{Code: v}
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		event.Outcome = audit.Failed
		return "", errors.New("uid lookup unavailable")
	}
	target, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		if api.IsMissing(err) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.Failed
		}
		return "", err
	}
	if target.IsAnonymized() {
		event.Outcome = audit.Denied
		return "", ErrAccountAnonymized
	}
	if target.IsMemorialized() {
		event.Outcome = audit.Denied
		return "", ErrAccountMemorialized
	}
	passwords, releaseHash, err := s.Passwords.ReserveHash(ctx)
	if err != nil {
		event.Outcome = audit.Failed
		return "", err
	}
	defer releaseHash()
	hash, err := passwords.Hash(ctx, newPassword)
	if err != nil {
		event.Outcome = audit.Failed
		return "", err
	}
	token, err := credentials.NewOpaqueToken()
	if err != nil {
		event.Outcome = audit.Failed
		return "", err
	}
	now := clock.Now(s.Clock).UnixMilli()
	if err := s.Store.SetPassword(ctx, target, hash, token, "", now); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return "", err
	}
	if err := s.Store.RevokeAllSessions(ctx, target.UUID, "", now); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return "", err
	}
	if err := lifecycle.RunCredentialRevocations(ctx, s.RevocationHooks, target.UUID, access.RevokeReasonPasswordReset, now); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return "", err
	}
	event.Outcome = audit.Succeeded
	return target.UUID, nil
}

// AdminListSessions returns all active interactive sessions for uid.
func (s *Accounts) AdminListSessions(ctx context.Context, uid int64) ([]api.SessionInfo, error) {
	if uid <= 0 {
		return nil, ErrInvalidPolicyInput
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		return nil, errors.New("uid lookup unavailable")
	}
	target, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		return nil, err
	}
	return s.Store.ListActiveSessions(ctx, target.UUID, clock.Now(s.Clock).UnixMilli())
}

// AdminRevokeSession kicks a single active session belonging to uid.
func (s *Accounts) AdminRevokeSession(ctx context.Context, actor access.Principal, uid int64, sessionID string) (bool, error) {
	sessionID = strings.TrimSpace(sessionID)
	event := audit.Event{
		Action:  audit.Define("accounts.admin.session.revoke"),
		Actor:   audit.UUID(actor.AccountID),
		Object:  audit.Ref("session", sessionID),
		Outcome: audit.Unconfirmed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	if uid <= 0 || sessionID == "" {
		event.Outcome = audit.Denied
		return false, ErrInvalidPolicyInput
	}
	if v, pErr := s.effectivePolicy().CheckTargetAction(ctx, actor.AccountID, uid, policy.ActionSessionRevoke); pErr != nil {
		event.Outcome = audit.Failed
		return false, pErr
	} else if v != "" {
		event.Outcome = audit.Denied
		return false, policy.ViolationError{Code: v}
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		event.Outcome = audit.Failed
		return false, errors.New("uid lookup unavailable")
	}
	target, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		if api.IsMissing(err) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.Failed
		}
		return false, err
	}
	okRevoked, err := s.Store.RevokeOwnedSession(ctx, target.UUID, sessionID, clock.Now(s.Clock).UnixMilli())
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return false, err
	}
	if !okRevoked {
		event.Outcome = audit.Unchanged
		return false, nil
	}
	event.Outcome = audit.Succeeded
	return true, nil
}

// AdminRevokeAllSessions kicks all active sessions and refresh token families for uid.
func (s *Accounts) AdminRevokeAllSessions(ctx context.Context, actor access.Principal, uid int64) error {
	event := audit.Event{
		Action:  audit.Define("accounts.admin.sessions.revoke_all"),
		Actor:   audit.UUID(actor.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Unconfirmed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	if uid <= 0 {
		event.Outcome = audit.Denied
		return ErrInvalidPolicyInput
	}
	if v, pErr := s.effectivePolicy().CheckTargetAction(ctx, actor.AccountID, uid, policy.ActionSessionRevoke); pErr != nil {
		event.Outcome = audit.Failed
		return pErr
	} else if v != "" {
		event.Outcome = audit.Denied
		return policy.ViolationError{Code: v}
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		event.Outcome = audit.Failed
		return errors.New("uid lookup unavailable")
	}
	target, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		if api.IsMissing(err) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.Failed
		}
		return err
	}
	now := clock.Now(s.Clock).UnixMilli()
	if err := s.Store.RevokeAllSessions(ctx, target.UUID, "", now); err != nil {
		event.Outcome = audit.WriteFailure(err)
		return err
	}
	event.Outcome = audit.Succeeded
	return nil
}

// AdminCancelDeactivation restores a cooling-off account back to active state on behalf of an administrator.
func (s *Accounts) AdminCancelDeactivation(ctx context.Context, actor access.Principal, uid int64) (string, error) {
	event := audit.Event{
		Action:  audit.Define("accounts.admin.deactivation.cancel"),
		Actor:   audit.UUID(actor.AccountID),
		Object:  audit.UID(uid),
		Outcome: audit.Unconfirmed,
	}
	defer func() { audit.Emit(ctx, s.Audit, event) }()

	if uid <= 0 {
		event.Outcome = audit.Denied
		return "", ErrInvalidPolicyInput
	}
	if v, pErr := s.effectivePolicy().CheckTargetAction(ctx, actor.AccountID, uid, policy.ActionDeactivationCancel); pErr != nil {
		event.Outcome = audit.Failed
		return "", pErr
	} else if v != "" {
		event.Outcome = audit.Denied
		return "", policy.ViolationError{Code: v}
	}
	idLookup, ok := s.Store.(api.IdentifierLookup)
	if !ok {
		event.Outcome = audit.Failed
		return "", errors.New("uid lookup unavailable")
	}
	target, err := idLookup.ByUID(ctx, uid)
	if err != nil {
		if api.IsMissing(err) {
			event.Outcome = audit.Denied
		} else {
			event.Outcome = audit.Failed
		}
		return "", err
	}
	lmStore, ok := s.Store.(api.LifecycleManagerStore)
	if !ok {
		event.Outcome = audit.Failed
		return "", errors.New("lifecycle store unavailable")
	}
	cancelled, err := lmStore.CancelDeactivation(ctx, target.UUID, clock.Now(s.Clock).UnixMilli())
	if err != nil {
		event.Outcome = audit.WriteFailure(err)
		return "", err
	}
	if !cancelled {
		event.Outcome = audit.Denied
		return "", ErrNotDeactivating
	}
	event.Outcome = audit.Succeeded
	return target.UUID, nil
}
