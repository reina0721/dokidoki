package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Resolver     store.VideoResolver
	Profiles     store.ProfileCards
	Blocking     store.ContentPolicy
	Relations    store.BlockRelations
	Observer     telemetry.Observer
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &store.CommentStore{
		DB:        in.Connection,
		Tx:        in.Transactions,
		Resolver:  in.Resolver,
		Profiles:  in.Profiles,
		Blocking:  in.Blocking,
		Relations: in.Relations,
		Observer:  in.Observer,
	}, nil
}
