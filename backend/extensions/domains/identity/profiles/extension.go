package profiles

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/http"
)

type Operations = api.Store
type Guard = httpapi.Guard

type RouteInputs struct {
	Routes     transport.Routes
	Operations Operations
	Accounts   AccountDirectory
	Names      api.Names
	Decisions  Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func BindRoutes(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Operations,
		Names:     in.Names,
		Accounts:  in.Accounts,
		Guard:     in.Decisions,
		Responder: in.Responder,
		Audit:     in.Audit,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
