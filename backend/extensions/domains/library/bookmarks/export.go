package bookmarks

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/store"
)

type ExportInputs struct {
	Store datastore.Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "bookmarks",
		Filename: "bookmarks-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			return store.ExportAccountBookmarks(ctx, in.Store, accountID)
		},
	})
}

type CleanupInputs struct {
	Store datastore.Store
	Hooks content.CleanupSink
}

func RegisterCleanup(in CleanupInputs) error {
	return in.Hooks.AddCleanupHook(content.CleanupHook{
		ID: "bookmarks",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			return store.CleanupAccountBookmarks(ctx, in.Store, accountID)
		},
	})
}
