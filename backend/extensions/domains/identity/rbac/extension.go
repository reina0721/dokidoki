package rbac

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/http"
)

type Protection = endpoint.Guard
type Repository = api.Repository
type GovernanceGuard = endpoint.GovernanceGuard

type RouteInputs struct {
	Routes     transport.Routes
	Repository Repository
	Decisions  Protection
	Responder  transport.Responder
	Audit      audit.Recorder
	Clock      clock.Source
	Governance GovernanceGuard
}

func RegisterRoutes(in RouteInputs) error {
	h := endpoint.New(in.Repository, in.Decisions, in.Responder, in.Audit, in.Clock)
	h.Governance = in.Governance
	return h.Register(in.Routes)
}
