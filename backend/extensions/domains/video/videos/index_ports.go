package videos

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
)

type IndexClaims interface{ indexworker.Ledger }
type IndexOperator interface{ indexworker.Operator }
type IndexInventory interface{ indexworker.InventoryReader }
type IndexRestorer interface{ indexworker.Restorer }
type PublicationIntents interface{ persistence.IndexIntents }
type IndexEnrollment interface {
	Enroll(context.Context, int64) error
}
