//go:build !dokidoki_independent_store

package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

type Database = store.Database
type Accounts = store.Accounts
type SessionLock = store.SessionLock
type Profiles = store.Profiles
type Privacy = store.Privacy

type ReadOutputs struct {
	Following   api.Following
	FeedAuthors api.FeedAuthors
}

func BindRead(db Database) (result ReadOutputs, bindErr error) {
	s := &store.Feed{DB: db}
	return ReadOutputs{Following: s, FeedAuthors: s}, nil
}

func RegisterRead(db Database) (api.Following, api.FeedAuthors, error) {
	out, err := BindRead(db)
	return out.Following, out.FeedAuthors, err
}

type Dependencies struct {
	DB       Database
	Tx       transaction.Transactor
	Accounts Accounts
	Locks    SessionLock
	Profiles Profiles
	Privacy  Privacy
	Guard    Guard
	Cookies  Cookies
	JSON     JSON
}

func RegisterHTTP(out transport.Routes, d Dependencies) error {
	return BindHTTP(out, d.DB, d.Tx, d.Accounts, d.Locks, d.Profiles, d.Privacy, d.Guard, d.Cookies, d.JSON, nil)
}
func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, privacy Privacy, guard Guard, cookies Cookies, codec JSON, policy admission.Policy) error {
	native := &store.Feed{DB: db, Tx: tx, Accounts: accounts, Locks: locks, Profiles: profiles, Privacy: privacy, Admission: policy}
	if err := RegisterMutations(HTTPInputs{Routes: out, Changes: native, Guard: guard, Cookies: cookies, JSON: codec}); err != nil {
		return err
	}
	return RegisterLists(ListInputs{Routes: out, Pages: native, Cookies: cookies, JSON: codec})
}

type ChangesInputs struct {
	Database     store.Database
	Transactions transaction.Transactor
	Accounts     store.Accounts
	SessionLock  store.SessionLock
	Admission    admission.Policy
	Clock        clock.Source
}

func BindChanges(in ChangesInputs) (repo Changes, err error) {
	return &store.Feed{DB: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Admission: in.Admission, Clock: in.Clock}, nil
}

type PagesInputs struct {
	Database store.Database
	Accounts store.Accounts
	Privacy  store.Privacy
}

func BindPages(in PagesInputs) (repo Pages, err error) {
	return &store.Feed{DB: in.Database, Accounts: in.Accounts, Privacy: in.Privacy}, nil
}
