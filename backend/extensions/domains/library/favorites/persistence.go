package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type StoreInputs struct {
	Database     dbconn.Connection
	Transactions transaction.Transactor
}

func BindRepository(in StoreInputs) (result Repository, err error) {
	return store.New(in.Database, in.Transactions), nil
}
