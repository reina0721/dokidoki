package subtitles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetUseInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "subtitles",
		Reader: store.AssetReader{Database: in.Database},
	})
}
