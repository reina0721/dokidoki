package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func (s *Store) requireTransaction(ctx context.Context) error {
	if s.store == nil {
		return errors.New("active account transaction required")
	}
	_, active, err := transaction.HandleFrom(ctx, s.store.Owner())
	if err != nil {
		return err
	}
	if !active {
		return errors.New("active account transaction required")
	}
	return nil
}

// Within runs fn inside a local transaction owned by domains.accounts.
func (s *Store) Within(ctx context.Context, fn func(context.Context) error) error {
	if s.store == nil {
		return fn(ctx)
	}
	return s.store.WithinTx(ctx, fn)
}
