package danmaku

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/store"
)

type StoreInputs struct {
	Store      datastore.Store
	Resolver   store.VideoResolver
	AuthorFeed store.AuthorVideos
	Blocking   store.ContentPolicy
	Relations  store.BlockRelations
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.DanmakuStore{
		Store:      in.Store,
		Resolver:   in.Resolver,
		AuthorFeed: in.AuthorFeed,
		Blocking:   in.Blocking,
		Relations:  in.Relations,
	}, nil
}

type SetupInputs struct{ Schemas datastore.SchemaSink }

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.danmaku.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(store.Schema())
}

type InspectionInputs struct {
	Store datastore.Store
	Out   port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Store))
}
