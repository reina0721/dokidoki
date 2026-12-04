package sqlite

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/records"
	store "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/store/sqlite"
)

type Setup = struct {
	ID         string
	Version    int
	Statements []string
}
type SetupSink interface{ AddSetup(Setup) error }

func RegisterSetup(sink SetupSink) error {
	return sink.AddSetup(Setup{ID: "feedgroups", Version: 1, Statements: store.Schema()})
}

type Database interface{ store.Database }
type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
	Boundary     store.Joined
}
type Records interface{ records.Store }

func BindRecords(in StoreInputs) (result Records, err error) {
	return store.Store{DB: in.Database, Transactions: in.Transactions, Boundary: in.Boundary}, nil
}
func BindAuthors(db Database) (result api.Authors, err error) { return store.Store{DB: db}, nil }
func BindAssetInspection(db Database) (reader media.Reader, err error) {
	return store.Store{DB: db}, nil
}
