package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
)

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{ID: "videos", Reader: persistence.AssetReader{Store: in.Store}})
}
