package videos

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexworker"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
)

type IndexClaims interface{ indexworker.Ledger }
type IndexOperator interface{ indexworker.Operator }
type IndexInventory interface{ indexworker.InventoryReader }
type IndexRestorer interface{ indexworker.Restorer }
type PublicationIntents interface{ publication.Intents }
type IndexEnrollment interface {
	Enroll(context.Context, int64) error
}
