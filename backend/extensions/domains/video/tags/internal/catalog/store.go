package catalog

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

// Store reads the current catalog and assigns IDs to newly registered tags.
type Store interface {
	Create(context.Context, []api.TagLanguage) (int64, error)
	Search(context.Context, string) ([]api.TagSnapshot, error)
	ByIDs(context.Context, []float64) ([]api.TagSnapshot, error)
}
