package favorites

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
)

type ExportInputs struct {
	Store datastore.Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "favorites",
		Filename: "favorites-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			return store.ExportAccountFavorites(ctx, in.Store, accountID)
		},
	})
}
