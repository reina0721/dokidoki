package relationships

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/http"
)

type Store = api.Store
type Guard = httpapi.Guard

type RouteInputs struct {
	Routes    transport.Routes
	Store     Store
	Guard     Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Guard:     in.Guard,
		Responder: in.Responder,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
