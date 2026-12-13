package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/api"
)

// SetRoles updates an account's RBAC roles in accounts' own routed store.
// Always invalidates session cache; force-revokes all active sessions whenever any
// previously granted role is removed (demotion / role revocation).
func (s *Store) SetRoles(ctx context.Context, accountID string, roles []string, now int64) error {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return absentAccount{datastore.ErrNotFound}
	}
	opCtx := s.store.DetachTx(ctx)
	var prev struct {
		Roles []string `store:"roles"`
	}
	err := s.accounts().FindOneAndUpdate(
		opCtx,
		datastore.Eq("UUID", accountID),
		datastore.NewMutation().Set("roles", roles).Set("editDateTime", now),
		datastore.FindOneAndUpdateOptions{ReturnAfter: false, Projection: []string{"roles"}},
		&prev,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return absentAccount{datastore.ErrNotFound}
	}
	if err != nil {
		return err
	}
	if roleRevoked(prev.Roles, roles) {
		if err := s.RevokeAllSessions(opCtx, accountID, "", now); err != nil {
			return err
		}
	} else {
		s.invalidateAccountSessions(opCtx, accountID)
	}
	return nil
}

func roleRevoked(oldRoles, newRoles []string) bool {
	for _, oldRole := range oldRoles {
		if !slices.Contains(newRoles, oldRole) {
			return true
		}
	}
	return false
}

// CountActiveWithRole counts accounts holding role whose lifecycle is active and who are not currently banned.
// Uses DetachTx so cross-leaf governance checks remain strictly decoupled from caller-owned transactions.
func (s *Store) CountActiveWithRole(ctx context.Context, role, excludeAccountID string, now int64) (int64, error) {
	role = strings.TrimSpace(role)
	if role == "" {
		return 0, nil
	}
	opCtx := s.store.DetachTx(ctx)
	filter := datastore.Eq("roles", role)
	if trimmedExclude := strings.TrimSpace(excludeAccountID); trimmedExclude != "" {
		filter = datastore.And(filter, datastore.Ne("UUID", trimmedExclude))
	}
	var rows []document
	if err := s.accounts().Find(
		opCtx,
		filter,
		datastore.FindOptions{
			Projection: []string{"UUID", "roles", "lifecycleState", "restrictionState", "bannedUntil"},
			Limit:      128,
		},
		&rows,
	); err != nil {
		return 0, err
	}
	var active int64
	for _, row := range rows {
		cred := api.Credentials(row)
		if !slices.Contains(cred.Roles, role) {
			continue
		}
		if cred.EffectiveLifecycleState() != "active" {
			continue
		}
		if cred.IsBanned(now) {
			continue
		}
		active++
	}
	return active, nil
}

// SetRestriction applies a timed or permanent mute/ban to an account by UID.
// Banned accounts have all active sessions immediately revoked; muted accounts
// have their session cache invalidated so active tokens observe mutedUntil immediately.
func (s *Store) SetRestriction(ctx context.Context, uid int64, state string, until *int64, reason, actorID string, now int64) (api.RestrictedAccount, error) {
	if uid <= 0 || (state != "muted" && state != "banned") {
		return api.RestrictedAccount{}, errors.New("invalid restriction input")
	}
	mut := datastore.NewMutation().
		Set("restrictionState", state).
		Set("restrictionReason", strings.TrimSpace(reason)).
		Set("restrictedAt", now).
		Set("restrictedBy", actorID).
		Set("editDateTime", now)
	if state == "banned" {
		if until != nil && *until > 0 {
			mut = mut.Set("bannedUntil", *until)
		} else {
			mut = mut.Set("bannedUntil", int64(0))
		}
		mut = mut.Unset("mutedUntil")
	} else {
		if until != nil && *until > 0 {
			mut = mut.Set("mutedUntil", *until)
		} else {
			mut = mut.Set("mutedUntil", int64(0))
		}
		mut = mut.Unset("bannedUntil")
	}
	var updated document
	err := s.accounts().FindOneAndUpdate(
		ctx,
		datastore.Eq("uid", uid),
		mut,
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RestrictedAccount{}, absentAccount{datastore.ErrNotFound}
	}
	if err != nil {
		return api.RestrictedAccount{}, err
	}
	if state == "banned" {
		if err := s.RevokeAllSessions(ctx, updated.UUID, "", now); err != nil {
			return api.RestrictedAccount{}, err
		}
	} else {
		s.invalidateAccountSessions(ctx, updated.UUID)
	}
	return toRestrictedAccount(updated), nil
}

// ClearRestriction lifts any active mute/ban on an account by UID and invalidates its session cache.
func (s *Store) ClearRestriction(ctx context.Context, uid int64, actorID string, now int64) (api.RestrictedAccount, error) {
	if uid <= 0 {
		return api.RestrictedAccount{}, errors.New("invalid uid")
	}
	var updated document
	err := s.accounts().FindOneAndUpdate(
		ctx,
		datastore.Eq("uid", uid),
		datastore.NewMutation().
			Set("restrictionState", "active").
			Set("restrictedBy", actorID).
			Set("editDateTime", now).
			Unset("mutedUntil", "bannedUntil", "restrictionReason", "restrictedAt"),
		datastore.FindOneAndUpdateOptions{ReturnAfter: true},
		&updated,
	)
	if errors.Is(err, datastore.ErrNotFound) {
		return api.RestrictedAccount{}, absentAccount{datastore.ErrNotFound}
	}
	if err != nil {
		return api.RestrictedAccount{}, err
	}
	s.invalidateAccountSessions(ctx, updated.UUID)
	return toRestrictedAccount(updated), nil
}

// ListRestricted lists currently active muted/banned accounts (excluding expired restrictions).
func (s *Store) ListRestricted(ctx context.Context, state string, page, pageSize int, now int64) ([]api.RestrictedAccount, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	activeBan := datastore.And(
		datastore.Eq("restrictionState", "banned"),
		datastore.Or(
			datastore.Eq("bannedUntil", nil),
			datastore.Lte("bannedUntil", int64(0)),
			datastore.Gt("bannedUntil", now),
		),
	)
	activeMute := datastore.And(
		datastore.Eq("restrictionState", "muted"),
		datastore.Or(
			datastore.Eq("mutedUntil", nil),
			datastore.Lte("mutedUntil", int64(0)),
			datastore.Gt("mutedUntil", now),
		),
	)
	var filter datastore.Filter
	switch state {
	case "banned":
		filter = activeBan
	case "muted":
		filter = activeMute
	default:
		filter = datastore.Or(activeBan, activeMute)
	}
	total, err := s.accounts().Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []api.RestrictedAccount{}, 0, nil
	}
	var rows []document
	if err := s.accounts().Find(
		ctx,
		filter,
		datastore.FindOptions{
			Sort:  []datastore.SortField{datastore.Desc("restrictedAt"), datastore.Asc("uid")},
			Skip:  int64(page-1) * int64(pageSize),
			Limit: int64(pageSize),
		},
		&rows,
	); err != nil {
		return nil, 0, err
	}
	out := make([]api.RestrictedAccount, 0, len(rows))
	for _, row := range rows {
		out = append(out, toRestrictedAccount(row))
	}
	return out, total, nil
}

func toRestrictedAccount(d document) api.RestrictedAccount {
	var uid int64
	if d.UID != nil {
		uid = *d.UID
	}
	return api.RestrictedAccount{
		AccountID:         d.UUID,
		UID:               uid,
		Email:             d.Email,
		Roles:             d.Roles,
		RestrictionState:  d.RestrictionState,
		MutedUntil:        d.MutedUntil,
		BannedUntil:       d.BannedUntil,
		RestrictionReason: d.RestrictionReason,
		RestrictedAt:      d.RestrictedAt,
	}
}
