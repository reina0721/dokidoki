package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

type lockFailure string

func (e lockFailure) AccountLockReason() string { return string(e) }
func (e lockFailure) Error() string {
	if e == "user" {
		return "account UID missing"
	}
	return "invalid account session"
}
func (e lockFailure) Is(other error) bool {
	var target interface{ AccountLockReason() string }
	return errors.As(other, &target) && target.AccountLockReason() == string(e)
}

const ErrAccountLockUser lockFailure = "user"
const ErrAccountLockSession lockFailure = "session"

// LockSession verifies the account and active session token in accounts' own routed store.
func (s *Store) LockSession(ctx context.Context, uuid, token string) (int64, func() error, error) {
	opCtx := s.store.DetachTx(ctx)
	accounts := s.accounts()
	var previous struct {
		UID int64 `store:"uid"`
	}
	err := datastore.ErrNotFound
	if token != "" {
		err = accounts.FindOne(
			opCtx,
			datastore.And(datastore.Eq("UUID", uuid), datastore.Eq("token", token)),
			datastore.FindOneOptions{Projection: []string{"uid"}},
			&previous,
		)
	}
	if errors.Is(err, datastore.ErrNotFound) {
		var owner struct {
			UID int64 `store:"uid"`
		}
		err = accounts.FindOne(
			opCtx,
			datastore.Eq("UUID", uuid),
			datastore.FindOneOptions{Projection: []string{"uid"}},
			&owner,
		)
		if errors.Is(err, datastore.ErrNotFound) || (err == nil && owner.UID == 0) {
			return 0, nil, ErrAccountLockUser
		}
		if err == nil {
			return 0, nil, ErrAccountLockSession
		}
	}
	if err != nil {
		return 0, nil, err
	}
	if previous.UID == 0 {
		return 0, nil, ErrAccountLockUser
	}
	return previous.UID, func() error { return nil }, nil
}
