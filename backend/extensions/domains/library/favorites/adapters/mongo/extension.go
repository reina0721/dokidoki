package mongo

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/store/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type SetupSink interface{ AddSetup(Setup) error }

type SetupInputs struct {
	Setups  SetupSink
	Indexes store.Indexes
}

func RegisterSetups(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "favorites", Order: 100, Ensure: store.EnsureIndex(in.Indexes)})
}

func BindRepository(in StoreInputs) (result api.Repository, err error) {
	if in.Database == nil || in.Documents == nil || in.Transactions == nil || in.Boundary == nil {
		return nil, errors.New("favorites requires a Mongo database, document adapter and transaction boundary")
	}
	return store.Store{Database: in.Database, Docs: in.Documents, Tx: in.Transactions, Boundary: in.Boundary}, nil
}

type StoreInputs struct {
	Boundary     store.Joined
	Database     store.Database
	Documents    store.Documents
	Transactions transaction.Transactor
}
