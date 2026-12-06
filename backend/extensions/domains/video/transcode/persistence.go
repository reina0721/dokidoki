package transcode

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreInputs struct {
	Database dbconn.Connection
}

type StoreOutputs struct {
	Store     api.Store
	Manifests api.ManifestReader
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s := store.New(in.Database)
	return StoreOutputs{Store: s, Manifests: s}, nil
}
