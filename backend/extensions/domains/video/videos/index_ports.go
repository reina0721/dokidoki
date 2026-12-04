package videos

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
)

type IndexClaims interface{ indexworker.Ledger }
type IndexOperator interface{ indexworker.Operator }
type IndexInventory interface{ indexworker.InventoryReader }
type IndexRestorer interface{ indexworker.Restorer }
type PublicationIntents interface {
	BeginReview(context.Context, int64, api.ReviewIntent) (int64, error)
	GuardReview(context.Context, int64, int64) error
	ConfirmReview(context.Context, int64, int64) error
	ReviewCommitted(context.Context, int64, int64, string) (bool, error)
	Recheck(context.Context, int64) error
}
type IndexEnrollment interface {
	Enroll(context.Context, int64) error
}
