package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/http"
)

type Repository = api.Repository
type Guard = httpapi.Guard
type ListGuard = httpapi.ListGuard

type RouteInputs struct {
	Routes    transport.Routes
	Store     Repository
	Guard     Guard
	Responder transport.Responder
	Lists     ListGuard
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Guard:     in.Guard,
		Responder: in.Responder,
		Lists:     in.Lists,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
