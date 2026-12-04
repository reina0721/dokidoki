//go:build !dokidoki_independent_store

package verification

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/factor"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mongo/statement"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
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
