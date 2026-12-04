package mongotest

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// SessionView classifies the raw driver contexts supplied by the native
// repository tests. Product repositories receive their selected pool boundary.
type SessionView struct{ Database *mongo.Database }

func (v SessionView) View(ctx context.Context) (transaction.View, error) {
	if err := ctx.Err(); err != nil {
		return transaction.Public, err
	}
	session := mongo.SessionFromContext(ctx)
	if session == nil {
		return transaction.Public, nil
	}
	if session.Client() != v.Database.Client() {
		return transaction.Public, mongo.ErrWrongClient
	}
	if session.TransactionRunning() {
		return transaction.Active, nil
	}
	return transaction.Private, nil
}
