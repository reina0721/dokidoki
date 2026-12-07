package decorations

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/hotcache"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/decorations/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type Connection = docconn.Connection

type StoreInputs struct {
	Database     Connection
	Transactions transaction.Transactor
	Cache        hotcache.Factory
	Clock        clock.Source
}

type StoreOutputs struct {
	Store    api.Store
	Equipped api.DecorationReader
	Stickers api.StickerValidator
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	s, err := store.New(in.Database, in.Transactions, in.Cache, in.Clock)
	if err != nil {
		return StoreOutputs{}, err
	}
	return StoreOutputs{
		Store:    s,
		Equipped: s,
		Stickers: s,
	}, nil
}
