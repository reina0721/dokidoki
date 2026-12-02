package votes

import (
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
	service := ballot.Ballot{Store: persistence.Ledger{DB: p.DB, Tx: p.Tx, Locks: p.Locks}}
	return httpapi.Register(out, service, p.Guard, p.Cookies, p.JSON)
}
