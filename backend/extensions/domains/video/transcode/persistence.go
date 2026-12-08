package transcode

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/store"
)

type StoreInputs struct {
	Store datastore.Store
}

type StoreOutputs struct {
	Store     api.Store
	Manifests api.ManifestReader
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s := store.New(in.Store)
	return StoreOutputs{Store: s, Manifests: s}, nil
}
