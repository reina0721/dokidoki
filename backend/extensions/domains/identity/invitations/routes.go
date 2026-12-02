package invitations

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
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
	return BindHTTP(out, deps.DB, deps.Tx, deps.Identity, deps.Issuer, deps.Guard, deps.Cookies, deps.JSON, nil)
}
func BindHTTP(out transport.Routes, db Database, tx transaction.Transactor, identity Identity, issuer Issuer, guard Guard, cookies Cookies, codec JSON, policy admission.Policy) error {
	return BindSources(out, db, tx, identity, issuer, guard, cookies, codec, policy, nil, nil)
}

func BindSources(out transport.Routes, db Database, tx transaction.Transactor, identity Identity, issuer Issuer, guard Guard, cookies Cookies, codec JSON, policy admission.Policy, wall clock.Source, random entropy.Generator) error {
	s := &store.Store{Database: db, Tx: tx, Issuer: issuer}
	return endpoint.Register(out, &issue.Accounts{Clock: wall, Random: random, Store: s, Admission: policy}, &query.Accounts{Store: s, Identity: identity}, guard, cookies, codec)
}
