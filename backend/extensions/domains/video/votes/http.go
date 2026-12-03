//go:build !dokidoki_independent_store

package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/internal/persistence"
)

type SessionLock = persistence.SessionLock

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
	return RegisterStoreHTTP(RouteInputs{
		Routes: out, Store: persistence.Ledger{DB: p.DB, Tx: p.Tx, Locks: p.Locks}, Guard: p.Guard, Cookies: p.Cookies, JSON: p.JSON,
	})
}
