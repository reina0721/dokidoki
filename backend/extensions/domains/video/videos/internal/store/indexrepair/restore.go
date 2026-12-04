package indexrepair

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/mongo"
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
	var server mongo.ServerError
	if errors.As(err, &server) {
		if server.HasErrorLabel("UnknownTransactionCommitResult") {
			return failure{err, "uncertain"}
		}
		return failure{err, "database"}
	}
	if mongo.IsNetworkError(err) {
		return failure{err, "database"}
	}
	return err
}
