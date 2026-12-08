package tags

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/http"
)

type Repository = api.Repository
type Guard = httpapi.Guard
type WorkLookup = httpapi.WorkLookup
type ContentPolicy = httpapi.ContentPolicy
type ModeratorPermission = httpapi.ModeratorPermission

type RouteInputs struct {
	Routes         transport.Routes
	Repository     Repository
	ContentSources api.ContentRegistry
	Works          WorkLookup
	ContentPolicy  ContentPolicy
	Permissions    ModeratorPermission
	RuntimeCfg     runtimecfg.Reader
	Guard          Guard
	Responder      transport.Responder
	Admission      admission.Policy
	Audit          audit.Recorder
	Clock          clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:          in.Repository,
		ContentSources: in.ContentSources,
		Works:          in.Works,
		ContentPolicy:  in.ContentPolicy,
		Permissions:    in.Permissions,
		RuntimeCfg:     in.RuntimeCfg,
		Guard:          in.Guard,
		Responder:      in.Responder,
		Admission:      in.Admission,
		Audit:          in.Audit,
		Clock:          in.Clock,
	}.Register(in.Routes)
}
