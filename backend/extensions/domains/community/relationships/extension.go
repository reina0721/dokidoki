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
	return BindTimedHTTP(HTTPInputs{
		Routes:       out,
		Database:     db,
		Transactions: tx,
		Accounts:     accounts,
		SessionLock:  locks,
		Profiles:     profiles,
		Privacy:      privacy,
		Guard:        guard,
		Cookies:      cookies,
		JSON:         codec,
		Admission:    policy,
		Clock:        nil,
	})
}

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	Accounts     Accounts
	SessionLock  SessionLock
	Profiles     Profiles
	Privacy      Privacy
	Guard        Guard
	Cookies      Cookies
	JSON         JSON
	Admission    admission.Policy
	Clock        clock.Source
}

func BindTimedHTTP(in HTTPInputs) error {
	s := &relations.Feed{Store: &store.Feed{Clock: in.Clock, DB: in.Database, Tx: in.Transactions, Accounts: in.Accounts, Locks: in.SessionLock, Profiles: in.Profiles, Privacy: in.Privacy, Admission: in.Admission}}
	if err := wire.RegisterFollow(in.Routes, s, in.Guard, in.Cookies, in.JSON); err != nil {
		return err
	}
	return wire.RegisterLists(in.Routes, s, in.Cookies, in.JSON)
}
