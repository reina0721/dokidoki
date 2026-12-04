package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/sqlite"
)

type Database = store.Database
type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type Setups interface{ AddSetup(Setup) error }

func RegisterSetup(sink Setups) error {
	return sink.AddSetup(Setup{ID: "factors", Version: 1, Statements: store.Schema()})
}

type FactorStorageInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     transaction.Boundary
	Factors      store.Accounts
}

func BindFactorStorage(in FactorStorageInputs) (repo api.FactorStorage, err error) {
	return &store.Repository{DB: in.Database, Tx: in.Transactions, Boundary: in.Boundary, Accounts: in.Factors}, nil
}

type MailStorageInputs struct {
	Database Database
	Boundary transaction.Boundary
	Waiter   clock.Waiter
}

func BindDeliveryStore(in MailStorageInputs) (delivery api.DeliveryStorage, err error) {
	return &store.Repository{DB: in.Database, Boundary: in.Boundary, Waiter: in.Waiter}, nil
}
func BindReceiptReview(db Database) (result api.ReceiptReview, err error) {
	return store.Ledger{DB: db}, nil
}
