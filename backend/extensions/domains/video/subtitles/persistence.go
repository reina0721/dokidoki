package subtitles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AssetReferences = store.AssetReferences

type StoreInputs struct {
	Database     docconn.Connection
	Transactions transaction.Transactor
	References   AssetReferences
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return store.New(in.Database, in.Transactions, in.References), nil
}
