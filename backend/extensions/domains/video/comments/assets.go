package comments

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
)

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	if in.Store == nil || in.Out == nil {
		return errors.New("comment asset uses registration requires datastore and sink")
	}
	return in.Out.AddSource(media.Source{
		ID:     "comments",
		Reader: store.NewAssetReader(in.Store),
	})
}
