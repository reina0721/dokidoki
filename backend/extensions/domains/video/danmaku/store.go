package danmaku

import (
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	storage "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/maintenance"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type StoreInputs struct {
	Connection   docconn.Connection
	Transactions transaction.Transactor
	Resolver     store.VideoResolver
	AuthorFeed   store.AuthorVideos
	Blocking     store.ContentPolicy
	Relations    store.BlockRelations
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.DanmakuStore{
		DB:         in.Connection,
		Tx:         in.Transactions,
		Resolver:   in.Resolver,
		AuthorFeed: in.AuthorFeed,
		Blocking:   in.Blocking,
		Relations:  in.Relations,
	}, nil
}

type SetupInputs struct{ Setups docconn.Preparations }

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(store.Preparation())
}

type InspectionInputs struct {
	Connection docconn.Connection
	Out        port.InspectionSink
}

func RegisterIndexInspections(in InspectionInputs) error {
	return in.Out.AddInspection(storage.Inspection(in.Connection))
}
