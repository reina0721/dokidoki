package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	wire "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/relations"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

type Database = store.Database
type Accounts = store.Accounts
type SessionLock = store.SessionLock
type Profiles = store.Profiles
type Privacy = store.Privacy
type Guard = wire.Guard
type Cookies = wire.Cookies
type JSON = wire.JSON

func RegisterRead(db Database) (api.Following, api.FeedAuthors, error) {
	s := &store.Feed{DB: db}
	return s, s, nil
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
	return BindTimedHTTP(out, db, tx, accounts, locks, profiles, privacy, guard, cookies, codec, policy, nil)
}

func BindTimedHTTP(out transport.Routes, db Database, tx transaction.Transactor, accounts Accounts, locks SessionLock, profiles Profiles, privacy Privacy, guard Guard, cookies Cookies, codec JSON, policy admission.Policy, source clock.Source) error {
	s := &relations.Feed{Store: &store.Feed{Clock: source, DB: db, Tx: tx, Accounts: accounts, Locks: locks, Profiles: profiles, Privacy: privacy, Admission: policy}}
	if err := wire.RegisterFollow(out, s, guard, cookies, codec); err != nil {
		return err
	}
	return wire.RegisterLists(out, s, cookies, codec)
}
