package verification

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/factor"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/statement"
)

type AccountState = store.Accounts

type FactorStorageInputs struct {
	Store   datastore.Store
	Factors AccountState
	Waiter  clock.Waiter
}

func BindFactorStorage(in FactorStorageInputs) (repo api.FactorStorage, err error) {
	return factor.New(in.Store, in.Factors).WithDelivery(in.Waiter, nil), nil
}

type MailStorageInputs struct {
	Store  datastore.Store
	Waiter clock.Waiter
}

func BindDeliveryStore(in MailStorageInputs) (delivery api.DeliveryStorage, err error) {
	return factor.New(in.Store, nil).WithDelivery(in.Waiter, statement.New(in.Store)), nil
}
