package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/ballot"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/persistence"
)

type SessionLock = persistence.SessionLock
type Guard = httpapi.Guard
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	SessionLock  SessionLock
	Guard        Guard
	Cookies      Cookies
	JSON         JSON
	Clock        clock.Source
}

func BindTimedHTTP(in HTTPInputs) error {
	service := ballot.Ballot{Store: persistence.Ledger{Clock: in.Clock, DB: in.Database, Tx: in.Transactions, Locks: in.SessionLock}}
	return httpapi.Register(in.Routes, service, in.Guard, in.Cookies, in.JSON)
}

// These registration signatures are used by applications built before clock and entropy injection.
type Ports struct {
	DB      Database
	Tx      transaction.Transactor
	Locks   SessionLock
	Guard   Guard
	Cookies Cookies
	JSON    JSON
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	return BindTimedHTTP(HTTPInputs{
		Routes:       out,
		Database:     p.DB,
		Transactions: p.Tx,
		SessionLock:  p.Locks,
		Guard:        p.Guard,
		Cookies:      p.Cookies,
		JSON:         p.JSON,
	})
}
