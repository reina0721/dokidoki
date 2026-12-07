package bookmarks

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type StoreInputs struct {
	Database docconn.Connection
	Clock    clock.Source
	Random   io.Reader
}

func BindStore(in StoreInputs) (result Store, err error) {
	return store.New(in.Database, in.Clock, in.Random), nil
}
