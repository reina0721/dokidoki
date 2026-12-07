package comments

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetUseInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	if in.Database == nil || in.Out == nil {
		return errors.New("comment asset uses registration requires database and sink")
	}
	return in.Out.AddSource(media.Source{
		ID:     "comments",
		Reader: store.NewAssetReader(in.Database),
	})
}
