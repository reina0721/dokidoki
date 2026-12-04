package session

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// The driver must see its original callback error for transaction retries.
// Add the portable category only after WithTransaction returns.
func classify(err error) error {
	if err == nil {
		return nil
	}
	var kind error
	server, ok := fault.As[mongo.ServerError](err)
	switch {
	case ok && server.HasErrorLabel("UnknownTransactionCommitResult"):
		kind = transaction.ErrCommitUnknown
	case ok && mongo.IsDuplicateKeyError(server):
		kind = transaction.ErrUnique
	case ok && (server.HasErrorCode(112) || server.HasErrorLabel("TransientTransactionError")):
		kind = transaction.ErrConflict
	case fault.Is(err, mongo.ErrNoDocuments):
		kind = transaction.ErrNotFound
	default:
		return err
	}
	return classified{kind: kind, cause: err}
}

// Keep diagnostic values private while retaining both native error identity
// and the classification for local adapters and neutral consumers.
type classified struct{ kind, cause error }

func (e classified) Error() string        { return e.kind.Error() }
func (e classified) Is(target error) bool { return target == e.kind }
func (e classified) Unwrap() error        { return e.cause }
