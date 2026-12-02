package invitations

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/query"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/store"
)

type Subject = endpoint.Subject
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Issuer interface {
	LockIssuer(context.Context, int64, string) (string, int64, func() error, error)
}
type Guard = endpoint.Decisions
type Cookies = endpoint.CookieReader
type JSON = endpoint.JSON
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
	s := &store.Store{Database: deps.DB, Tx: deps.Tx, Issuer: deps.Issuer}
	return endpoint.Register(out, &issue.Accounts{Store: s}, &query.Accounts{Store: s, Identity: deps.Identity}, deps.Guard, deps.Cookies, deps.JSON)
}
