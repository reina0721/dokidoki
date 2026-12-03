//go:build !dokidoki_independent_store

package danmaku

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/persistence"
)

type Database = persistence.Database
type Documents = persistence.Documents
type Visibility = persistence.Visibility

type Reader = api.Reader

func RegisterRead(db Database, adapter Documents, blocking Visibility) (api.Reader, error) {
	return persistence.List{DB: db, Adapter: adapter, Blocking: blocking}, nil
}

type PageInputs struct {
	Database  Database
	Documents Documents
	Blocking  persistence.Policy
}

func BindPage(in PageInputs) (result PageReader, err error) {
	return persistence.Page{Legacy: persistence.List{DB: in.Database, Adapter: in.Documents, Policy: in.Blocking}}, nil
}

type StoreInputs struct {
	Database Database
	Clock    clock.Source
}

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return persistence.Writer{DB: in.Database, Clock: in.Clock}, nil
}
