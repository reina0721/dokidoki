//go:build !dokidoki_independent_store

package invitations

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type Dependencies struct {
	DB       Database
	Tx       transaction.Transactor
	Identity Identity
	Issuer   Issuer
	Guard    Guard
	Cookies  Cookies
	JSON     JSON
}

func RegisterHTTP(out transport.Routes, deps Dependencies) error {
	return BindSources(HTTPInputs{Routes: out, Repository: &store.Store{Database: deps.DB, Tx: deps.Tx, Issuer: deps.Issuer}, Subjects: deps.Identity, Decisions: deps.Guard, Cookies: deps.Cookies, JSON: deps.JSON})
}
