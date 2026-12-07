package dataexport

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/dataexport/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type StoreInputs struct {
	Database docconn.Connection
	Clock    clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return store.New(in.Database, in.Clock), nil
}
