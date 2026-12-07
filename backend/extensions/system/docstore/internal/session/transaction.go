// Package session scopes retryable MongoDB transactions to the owning extension
// and physical client that created the session, blocking cross-extension transaction sharing.
package session

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

var ErrUnavailable = errors.New("document database is unavailable")

// Within executes an unscoped transaction (preserved for internal unit tests).
func Within(ctx context.Context, db *mongo.Database, fn func(context.Context) error) error {
	return WithinScoped(ctx, "", db, fn)
}

// WithinScoped executes a retryable snapshot transaction strictly isolated to owner.
// If ctx already carries an active transaction started by a different extension owner,
// ErrCrossOwnerTransaction is returned immediately.
func WithinScoped(ctx context.Context, owner string, db *mongo.Database, fn func(context.Context) error) error {
	if db == nil {
		return ErrUnavailable
	}
	if fn == nil {
		return errors.New("missing document transaction callback")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if activeOwner := transaction.OwnerFrom(ctx); activeOwner != "" && owner != "" && activeOwner != owner {
		return transaction.ErrCrossOwnerTransaction
	}
	run := func(sc context.Context) error {
		s := mongo.SessionFromContext(sc)
		opts := options.Transaction().SetReadConcern(readconcern.Snapshot()).SetReadPreference(readpref.Primary()).SetWriteConcern(writeconcern.Majority())
		_, err := s.WithTransaction(sc, func(tx context.Context) (any, error) {
			if owner != "" {
				tx = transaction.WithOwner(tx, owner)
			}
			return nil, fn(tx)
		}, opts)
		return commitResult(err)
	}
	if s := mongo.SessionFromContext(ctx); s != nil {
		if s.Client() != db.Client() {
			return transaction.ErrCrossOwnerTransaction
		}
		if s.TransactionRunning() {
			if owner != "" {
				ctx = transaction.WithOwner(ctx, owner)
			}
			return fn(ctx)
		}
		return run(ctx)
	}
	return db.Client().UseSession(ctx, run)
}

// Keep the original cause for private retry/error handling. The driver has
// completed its own transaction retry loop by the time this boundary runs.
type unconfirmed struct{ cause error }

func (e unconfirmed) Error() string        { return transaction.ErrCommitUnconfirmed.Error() }
func (e unconfirmed) Unwrap() error        { return e.cause }
func (e unconfirmed) Is(target error) bool { return target == transaction.ErrCommitUnconfirmed }

func commitResult(err error) error {
	if hasUnknownCommit(err) {
		return unconfirmed{err}
	}
	return err
}

func hasUnknownCommit(err error) bool {
	for err != nil {
		if labeled, ok := err.(mongo.ServerError); ok && labeled.HasErrorLabel("UnknownTransactionCommitResult") {
			return true
		}
		if group, ok := err.(interface{ Unwrap() []error }); ok {
			for _, cause := range group.Unwrap() {
				if hasUnknownCommit(cause) {
					return true
				}
			}
			return false
		}
		err = errors.Unwrap(err)
	}
	return false
}
