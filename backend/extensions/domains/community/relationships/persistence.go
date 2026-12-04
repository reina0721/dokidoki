package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type ReadOutputs struct {
	Following   api.Following
	FeedAuthors api.FeedAuthors
}

func BindRead(db dbconn.Connection) (result ReadOutputs, bindErr error) {
	s := store.NewRead(db)
	return ReadOutputs{Following: struct{ api.Following }{s}, FeedAuthors: struct{ api.FeedAuthors }{s}}, nil
}

type ChangesInputs struct {
	Connection   dbconn.Connection
	Transactions transaction.Transactor
	Accounts     store.Accounts
	SessionLock  store.SessionLock
	Admission    admission.Policy
	Clock        clock.Source
}

func BindChanges(in ChangesInputs) (repo Changes, err error) {
	return store.NewChanges(in.Connection, in.Transactions, in.Accounts, in.SessionLock, in.Admission, in.Clock), nil
}

type PagesInputs struct {
	Connection dbconn.Connection
	Accounts   store.Accounts
	Privacy    store.Privacy
}

func BindPages(in PagesInputs) (repo Pages, err error) {
	return store.NewPages(in.Connection, in.Accounts, in.Privacy), nil
}
