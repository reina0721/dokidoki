package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/accounts/internal/identifier"
)

type uidConflictError struct{ cause error }

func (e uidConflictError) Error() string   { return "target uid is already assigned" }
func (e uidConflictError) Unwrap() error   { return e.cause }
func (uidConflictError) UIDConflict() bool { return true }

type invalidUIDError struct{}

func (invalidUIDError) Error() string    { return "invalid account ID or target UID" }
func (invalidUIDError) InvalidUID() bool { return true }

// SwapUID atomically reassigns an account's public UID while preserving its
// immutable accountId (UUID) primary key and invalidating cached L1 sessions.
func (s *Store) SwapUID(ctx context.Context, accountID string, newUID int64) (int64, error) {
	if accountID == "" || newUID < 1 || newUID > identifier.MaxUID {
		return 0, invalidUIDError{}
	}
	var oldUID int64
	run := func(opCtx context.Context) error {
		var current struct {
			UUID        string `store:"UUID"`
			UID         *int64 `store:"uid"`
			OriginalUID *int64 `store:"originalUid,omitempty"`
		}
		err := s.accounts().FindOne(
			opCtx,
			datastore.Eq("UUID", accountID),
			datastore.FindOneOptions{Projection: []string{"UUID", "uid", "originalUid"}},
			&current,
		)
		if errors.Is(err, datastore.ErrNotFound) {
			return absentAccount{err}
		}
		if err != nil {
			return err
		}
		if current.UID != nil {
			oldUID = *current.UID
			if oldUID == newUID {
				return nil
			}
		}

		// Pre-check uniqueness before mutating user-auths so callers receive a
		// deterministic conflict error across all datastore backends.
		var clash struct {
			UUID string `store:"UUID"`
		}
		clashErr := s.accounts().FindOne(
			opCtx,
			datastore.And(datastore.Eq("uid", newUID), datastore.Ne("UUID", accountID)),
			datastore.FindOneOptions{Projection: []string{"UUID"}},
			&clash,
		)
		if clashErr == nil {
			return uidConflictError{}
		}
		if !errors.Is(clashErr, datastore.ErrNotFound) {
			return clashErr
		}

		conds := []datastore.Filter{datastore.Eq("UUID", accountID)}
		if current.UID != nil {
			conds = append(conds, datastore.Eq("uid", *current.UID))
		}
		now := s.nowMillis()
		mut := datastore.NewMutation().Set("uid", newUID).Set("editDateTime", now).Set("uidSwappedAt", now)
		if current.OriginalUID == nil && current.UID != nil && *current.UID > 0 {
			mut = mut.Set("originalUid", *current.UID)
		}
		res, err := s.accounts().UpdateOne(
			opCtx,
			datastore.And(conds...),
			mut,
			false,
		)
		if err != nil {
			if errors.Is(err, datastore.ErrDuplicateKey) {
				return uidConflictError{cause: err}
			}
			return err
		}
		if res.Matched != 1 {
			var probe struct {
				UUID string `store:"UUID"`
			}
			existsErr := s.accounts().FindOne(
				opCtx,
				datastore.Eq("UUID", accountID),
				datastore.FindOneOptions{Projection: []string{"UUID"}},
				&probe,
			)
			if errors.Is(existsErr, datastore.ErrNotFound) {
				return absentAccount{existsErr}
			}
			return uidConflictError{}
		}

		if _, err := s.sessions().UpdateMany(
			opCtx,
			datastore.And(datastore.Eq("accountId", accountID), datastore.Eq("revokedAt", nil)),
			datastore.NewMutation().Set("uid", newUID),
		); err != nil {
			return err
		}
		return nil
	}

	if err := s.store.WithinTx(ctx, run); err != nil {
		return 0, err
	}

	s.invalidateAccountSessions(ctx, accountID)
	return oldUID, nil
}
