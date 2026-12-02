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
type Ports struct {
	DB      Database
	Tx      transaction.Transactor
	Locks   SessionLock
	Guard   Guard
	Cookies Cookies
	JSON    JSON
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	return registerHTTP(out, p, nil)
}

func BindTimedHTTP(out transport.Routes, db Database, tx transaction.Transactor, locks SessionLock, guard Guard, cookies Cookies, json JSON, source clock.Source) error {
	return registerHTTP(out, Ports{db, tx, locks, guard, cookies, json}, source)
}

func registerHTTP(out transport.Routes, p Ports, source clock.Source) error {
	service := ballot.Ballot{Store: persistence.Ledger{Clock: source, DB: p.DB, Tx: p.Tx, Locks: p.Locks}}
	return httpapi.Register(out, service, p.Guard, p.Cookies, p.JSON)
}
