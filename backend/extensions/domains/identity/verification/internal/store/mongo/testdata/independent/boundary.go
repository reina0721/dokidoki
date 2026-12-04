package independent

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Boundary supplies the native session semantics of the standalone Mongo test fixture.
type Boundary struct{ transaction.Transactor }

func (b Boundary) View(ctx context.Context) (transaction.View, error) {
	if s := mongo.SessionFromContext(ctx); s != nil {
		if s.TransactionRunning() {
			return transaction.Active, nil
		}
		return transaction.Private, nil
	}
	return transaction.Public, ctx.Err()
}
func (b Boundary) RequireJoined(ctx context.Context) error {
	v, e := b.View(ctx)
	if e != nil {
		return e
	}
	if v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}
func (b Boundary) OwnCommit(ctx context.Context, fn func(context.Context) error) error {
	v, e := b.View(ctx)
	if e != nil {
		return e
	}
	if v == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	return b.Within(ctx, fn)
}
