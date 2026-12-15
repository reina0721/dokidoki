package transcode

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/store"
)

type AssetsInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssets(in AssetsInputs) error {
	if in.Out == nil {
		return nil
	}
	return in.Out.AddSource(media.Source{
		ID:     "transcode",
		Reader: store.AssetReader{Store: in.Store},
	})
}
