package dataexport

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/store"
)

type StoreInputs struct {
	Store datastore.Store
	Clock clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return store.New(in.Store, in.Clock), nil
}
