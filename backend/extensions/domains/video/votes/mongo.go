//go:build !dokidoki_independent_store

package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/persistence"
)

type Database = persistence.Database
type Accounts = persistence.Accounts

type SummaryInputs struct {
	Database Database
	Accounts Accounts
}

func RegisterSummary(db Database, accounts Accounts) (api.Reader, error) {
	return SelectSummary(persistence.Reader{Votes: persistence.Votes{DB: db}, Viewer: persistence.Viewer{Accounts: accounts}})
}

type StoreInputs struct {
	Database     Database
	Transactions transaction.Transactor
	SessionLock  SessionLock
	Clock        clock.Source
}

func BindVoteReader(in SummaryInputs) (reader ReadStore, err error) {
	return persistence.Reader{Votes: persistence.Votes{DB: in.Database}, Viewer: persistence.Viewer{Accounts: in.Accounts}}, nil
}
func BindVoteWriter(in StoreInputs) (writer WriteStore, err error) {
	return persistence.Ledger{Clock: in.Clock, DB: in.Database, Tx: in.Transactions, Locks: in.SessionLock}, nil
}
