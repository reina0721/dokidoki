package bookmarks

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/store"
)

type StoreInputs struct {
	Store  datastore.Store
	Clock  clock.Source
	Random io.Reader
}

func BindStore(in StoreInputs) (result Store, err error) {
	return store.New(in.Store, in.Clock, in.Random), nil
}
