package relationships

import (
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
	s := &relations.Feed{Store: &store.Feed{DB: d.DB, Tx: d.Tx, Accounts: d.Accounts, Locks: d.Locks, Profiles: d.Profiles, Privacy: d.Privacy}}
	if err := wire.RegisterFollow(out, s, d.Guard, d.Cookies, d.JSON); err != nil {
		return err
	}
	return wire.RegisterLists(out, s, d.Cookies, d.JSON)
}
