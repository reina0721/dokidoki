package invitations

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/api"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/invitations/internal/query"
)

type Subject = endpoint.Subject
type Identity interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}

type Guard = endpoint.Decisions
type Cookies = endpoint.CookieReader
type JSON = endpoint.JSON
type HTTPInputs struct {
	Routes     transport.Routes
	Repository api.Repository
	Subjects   Identity
	Decisions  Guard
	Cookies    Cookies
	JSON       JSON
	Admission  admission.Policy
	Clock      clock.Source
	Random     entropy.Generator
}

func BindSources(in HTTPInputs) error {
	return endpoint.Register(in.Routes, &issue.Accounts{Clock: in.Clock, Random: in.Random, Store: in.Repository, Admission: in.Admission}, &query.Accounts{Store: in.Repository, Identity: in.Subjects}, in.Decisions, in.Cookies, in.JSON)
}
