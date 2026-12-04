package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
)

type Repository = api.Repository
type Guard = httpapi.Guard
type CoverSigner = httpapi.CoverSigner

type RouteInputs struct {
	Routes     transport.Routes
	Repository Repository
	Covers     CoverSigner
	Guard      Guard
	Responder  transport.Responder
	Audit      audit.Recorder
	Admission  admission.Policy
	Clock      clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Repository,
		Covers:    in.Covers,
		Guard:     in.Guard,
		Responder: in.Responder,
		Audit:     in.Audit,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
