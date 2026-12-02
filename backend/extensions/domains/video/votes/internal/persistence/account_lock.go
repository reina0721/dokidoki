package persistence

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
)

type SessionLock interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}

func (v Ledger) lockAccount(ctx context.Context, uuid, token string) (int64, func() error, error) {
	uid, restore, err := v.Locks.LockSession(ctx, uuid, token)
	if err != nil {
		return 0, nil, lockError(err)
	}
	if uid < 1 {
		return 0, nil, ballot.ErrMissingUID
	}
	return uid, restore, nil
}
