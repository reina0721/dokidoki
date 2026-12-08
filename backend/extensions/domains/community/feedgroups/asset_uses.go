package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
)

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{ID: "groups", Reader: store.NewAssetReader(in.Store)})
}
