package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type Accounts = persistence.Accounts

type SummaryInputs struct {
	Connection dbconn.Connection
	Accounts   Accounts
}

type StoreInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	SessionLock  SessionLock
	Clock        clock.Source
}

func BindVoteReader(in SummaryInputs) (reader ReadStore, err error) {
	return persistence.Reader{Votes: persistence.Votes{DB: in.Connection}, Viewer: persistence.Viewer{Accounts: in.Accounts}}, nil
}
func BindVoteWriter(in StoreInputs) (writer WriteStore, err error) {
	return persistence.Ledger{Clock: in.Clock, DB: in.Connection, Tx: in.Transactions, Locks: in.SessionLock}, nil
}

type SessionLock = persistence.SessionLock

// These registration signatures are used by applications built before clock and entropy injection.
