package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/store"
)

type AssetUseInputs struct {
	Store datastore.Store
	Out   media.SourceSink
}

func RegisterAssetUses(in AssetUseInputs) error {
	return in.Out.AddSource(media.Source{ID: "profiles", Reader: store.AssetReader{Store: in.Store}})
}
