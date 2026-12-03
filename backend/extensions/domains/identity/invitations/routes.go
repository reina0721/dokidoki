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
	return BindSources(HTTPInputs{
		Routes: out, Database: deps.DB, Transactions: deps.Tx, Subjects: deps.Identity,
		Issuer: deps.Issuer, Decisions: deps.Guard, Cookies: deps.Cookies, JSON: deps.JSON,
	})
}

type HTTPInputs struct {
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	Subjects     Identity
	Issuer       Issuer
	Decisions    Guard
	Cookies      Cookies
	JSON         JSON
	Admission    admission.Policy
	Clock        clock.Source
	Random       entropy.Generator
}

func BindSources(in HTTPInputs) error {
	s := &store.Store{Database: in.Database, Tx: in.Transactions, Issuer: in.Issuer}
	return endpoint.Register(in.Routes, &issue.Accounts{Clock: in.Clock, Random: in.Random, Store: s, Admission: in.Admission}, &query.Accounts{Store: s, Identity: in.Subjects}, in.Decisions, in.Cookies, in.JSON)
}
