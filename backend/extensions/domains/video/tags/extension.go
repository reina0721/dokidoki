package tags

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/http"
)

type Repository = api.Repository
type Guard = httpapi.Guard

type RouteInputs struct {
	Routes     transport.Routes
	Repository Repository
	Guard      Guard
	Responder  transport.Responder
	Admission  admission.Policy
	Audit      audit.Recorder
	Clock      clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Repository,
		Guard:     in.Guard,
		Responder: in.Responder,
		Admission: in.Admission,
		Audit:     in.Audit,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
