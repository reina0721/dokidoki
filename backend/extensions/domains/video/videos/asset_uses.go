package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetUseInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{ID: "videos", Reader: persistence.AssetReader{Database: in.Database}})
}
