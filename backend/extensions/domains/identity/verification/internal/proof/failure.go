package proof

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Keep diagnostic text independent of provider details and client language.
// Consumers can retain the cause for cancellation and retry-label inspection.
type failure struct{ cause error }

func (*failure) Error() string   { return "verification proof could not be accepted" }
func (e *failure) Unwrap() error { return e.cause }

type rejection struct{ failure }

func (*rejection) BusinessRejected() bool { return true }

// The driver also reports server time limits and pool timeouts without wrapping
// context.DeadlineExceeded. This runs after the repository/transaction returns.
func (e *failure) Is(target error) bool {
	return target == context.DeadlineExceeded && store.MatchMongoError(e.cause, mongo.IsTimeout)
}

var invalidFactor = &rejection{}

// FromStore hides the provider text while retaining the original error chain.
func FromStore(err error) error {
	if err == nil {
		return nil
	}
	if fault.Is(err, mongo.ErrNoDocuments) {
		return &rejection{failure{cause: err}}
	}
	return &failure{cause: err}
}
