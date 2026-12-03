//go:build !dokidoki_independent_store

package verification

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/factor"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/statement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type AccountState = store.Accounts
type Database = store.Database

type FactorStorageInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Factors      AccountState
}

func BindFactorStorage(in FactorStorageInputs) (repo api.FactorStorage, err error) {
	return factor.New(in.Database, in.Transactions, in.Factors), nil
}
func RegisterRuntime(cfg Settings, db Database, tx transaction.Transactor, accounts AccountState) (*Runtime, error) {
	return BindRuntimeClock(RuntimeInputs{Settings: cfg, Repository: factor.New(db, tx, accounts)})
}

type MailStorageInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Waiter       clock.Waiter
}

func BindDeliveryStore(in MailStorageInputs) (delivery api.DeliveryStorage, err error) {
	return factor.New(in.Database, in.Transactions, nil).WithDelivery(in.Waiter, statement.New(in.Database)), nil
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}
type Setups interface{ AddSetup(Setup) error }
type Indexes = store.Indexes

type SetupInputs struct {
	Setups  Setups
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "factors", Order: 30, Ensure: func(ctx context.Context, db *mongo.Database) error {
		return store.EnsureUserFactorIndexes(ctx, db, in.Indexes)
	}})
}
