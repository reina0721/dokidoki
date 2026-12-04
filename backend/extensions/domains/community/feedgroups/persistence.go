package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func BindAuthors(db dbconn.Connection) (result api.Authors, err error) {
	return store.NewAuthors(db), nil
}

type StoreInputs struct {
	References   store.AssetReferences
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Accounts     store.Accounts
	Clock        clock.Source
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return struct{ Repository }{store.NewRepository(in.Connection, in.Transactions, in.Accounts, in.References, in.Clock)}, nil
}
