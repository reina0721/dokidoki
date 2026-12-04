package mongo

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	mongoassets "github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store/mongo"
)

type Database = mongoassets.Pool

type StoreOutputs struct {
	Journal    api.Journal
	References api.References
	Completion api.CompletionStore
}

type StoreInputs struct {
	Database Database
	Boundary transaction.Boundary
}

func BindStore(in StoreInputs) (out StoreOutputs, err error) {
	if in.Database == nil || in.Boundary == nil {
		return out, errors.New("missing asset storage dependency")
	}
	store := mongoassets.Store{Pool: in.Database, Transactions: in.Boundary}
	return StoreOutputs{store, store, store}, nil
}

func BindInventory(db Database) (result api.InventoryFacts, err error) {
	return mongoassets.Store{Pool: db}, nil
}
