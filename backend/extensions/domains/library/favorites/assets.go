package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetInputs struct {
	Database docconn.Connection
	Out      media.SourceSink
}

// RegisterAssets contributes assets.uses@1 ("favorites") so orphan GC protects favorite covers.
func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "favorites",
		Reader: store.AssetReader{Database: in.Database},
	})
}
