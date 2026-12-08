package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
)

type AssetInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

// RegisterAssets contributes assets.uses@1 ("favorites") so orphan GC protects favorite covers.
func RegisterAssets(in AssetInputs) error {
	return in.Out.AddSource(media.Source{
		ID:     "favorites",
		Reader: store.AssetReader{Store: in.Store},
	})
}
