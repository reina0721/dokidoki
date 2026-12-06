package bookmarks

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/bookmarks/internal/http"
)

type Store = api.Store
type Guard = httpapi.Guard
type ListGuard = httpapi.ListGuard

type RouteInputs struct {
	Routes     transport.Routes
	Store      Store
	RuntimeCfg runtimecfg.Reader
	Guard      Guard
	Responder  transport.Responder
	Lists      ListGuard
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:      in.Store,
		RuntimeCfg: in.RuntimeCfg,
		Guard:      in.Guard,
		Responder:  in.Responder,
		Lists:      in.Lists,
		Admission:  in.Admission,
		Clock:      in.Clock,
	}.Register(in.Routes)
}
