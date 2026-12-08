package subtitles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/store"
)

type AssetReferences = store.AssetReferences

type StoreInputs struct {
	Store      datastore.Store
	References AssetReferences
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return store.New(in.Store, in.References), nil
}
