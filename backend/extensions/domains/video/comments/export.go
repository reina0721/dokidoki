package comments

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
)

type ExportInputs struct {
	Store datastore.Store
	Out   content.ExportSink
}

func RegisterExport(in ExportInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("comment export registration requires datastore and sink")
	}
	return in.Out.AddExportSource(content.ExportSource{
		ID:       "comments",
		Filename: "comments-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			return store.ExportAccountData(ctx, in.Store, accountID)
		},
	})
}
