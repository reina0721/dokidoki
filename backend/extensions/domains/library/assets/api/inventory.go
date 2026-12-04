package api

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"time"
)

// InventoryFacts reads the asset owner's ledger. Other owners independently stream their reference slots.
type InventoryFacts interface {
	Tallies(context.Context, time.Time) ([]maintenance.Tally, error)
	Untracked(context.Context, []media.Use) (int64, error)
}
