package mongo

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/store/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Catalog interface{ catalog.RawStore }
type CatalogInputs struct {
	Database     store.Database
	Transactions transaction.Transactor
}

func BindRepository(in CatalogInputs) (result Catalog, err error) {
	return store.Store{DB: in.Database, Tx: in.Transactions}, nil
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}

type SetupSink interface{ AddSetup(Setup) error }
type Indexes = store.Indexes

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "video-tag", Order: 60, Ensure: store.EnsureIndexes(in.Indexes)})
}
