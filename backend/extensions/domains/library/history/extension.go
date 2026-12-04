package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/http"
)

type Writer = api.Writer
type Reader = api.Reader
type Guard = httpapi.Guard
type ListGuard = httpapi.ListGuard

type RouteInputs struct {
	Routes    transport.Routes
	Writer    Writer
	Reader    Reader
	Guard     Guard
	Responder transport.Responder
	Lists     ListGuard
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Writer:    in.Writer,
		Reader:    in.Reader,
		Guard:     in.Guard,
		Responder: in.Responder,
		Lists:     in.Lists,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
