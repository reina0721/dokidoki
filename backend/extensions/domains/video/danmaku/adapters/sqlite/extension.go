package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/playback"
	native "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/store/sqlite"
)

type Database interface{ native.Database }
type PageInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Incoming     native.Incoming
	Blocking     native.Policy
}

func BindPage(in PageInputs) (result api.PageReader, err error) {
	return native.Store{DB: in.Database, Tx: in.Transactions, Incoming: in.Incoming, Blocking: in.Blocking}, nil
}

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "danmaku", Version: 1, Statements: native.Schema()})
}

type StoreInputs struct{ Database Database }

type WriteStore interface{ playback.Store }

func BindStore(in StoreInputs) (store WriteStore, err error) {
	return native.Store{DB: in.Database}, nil
}
