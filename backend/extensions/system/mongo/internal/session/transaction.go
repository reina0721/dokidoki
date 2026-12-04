// Package session scopes retryable MongoDB transactions to the client that created the session.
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

var ErrUnavailable = errors.New("MongoDB database is unavailable")

func Within(ctx context.Context, db *mongo.Database, fn func(context.Context) error) (err error) {
	defer func() { err = classify(err) }()
	if db == nil {
		return ErrUnavailable
	}
	if fn == nil {
		return errors.New("missing MongoDB transaction callback")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	invoke := func(tx context.Context) error {
		err := fn(tx)
		// WithTransaction treats an explicitly aborted callback returning nil
		// as success. No caller may acknowledge a mutation in that state.
		if err == nil && !mongo.SessionFromContext(tx).TransactionRunning() {
			return transaction.ErrScopeEnded
		}
		return err
	}
	run := func(sc context.Context) error {
		s := mongo.SessionFromContext(sc)
		opts := options.Transaction().SetReadConcern(readconcern.Snapshot()).SetReadPreference(readpref.Primary()).SetWriteConcern(writeconcern.Majority())
		_, err := s.WithTransaction(sc, func(tx context.Context) (any, error) { return nil, invoke(tx) }, opts)
		return err
	}
	if s := mongo.SessionFromContext(ctx); s != nil {
		if s.Client() != db.Client() {
			return mongo.ErrWrongClient
		}
		if s.TransactionRunning() {
			return invoke(ctx)
		}
		return run(ctx)
	}
	return db.Client().UseSession(ctx, run)
}
