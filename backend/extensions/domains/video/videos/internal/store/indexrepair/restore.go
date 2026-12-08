package indexrepair

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type Restore struct {
	Next interface {
		RestoreIndex(context.Context, int64, func(context.Context) error) error
	}
}

func (r Restore) RestoreIndex(ctx context.Context, id int64, before func(context.Context) error) error {
	return StorageFailure(r.Next.RestoreIndex(ctx, id, before))
}

type failure struct {
	error
	reason string
}

func (f failure) Unwrap() error               { return f.error }
func (f failure) IndexStorageFailure() string { return f.reason }

func StorageFailure(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, transaction.ErrCommitUnconfirmed) {
		return failure{err, "uncertain"}
	}
	if errors.Is(err, datastore.ErrUnavailable) || errors.Is(err, datastore.ErrWriteFrozen) || errors.Is(err, datastore.ErrDuplicateKey) {
		return failure{err, "database"}
	}
	return err
}
