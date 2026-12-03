package rbac

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	endpoint "github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/http"
)

type Protection = endpoint.Guard
type Decimal = endpoint.Decimal
type JSON = endpoint.JSON
type Colors = endpoint.Colors

type Repository interface{ endpoint.Repository }
type RouteInputs struct {
	Routes      transport.Routes
	Repository  Repository
	Decisions   Protection
	Cookies     Decimal
	JSON        JSON
	Validator   Colors
	Audit       audit.Recorder
	Clock       clock.Source
	RandomBytes io.Reader
}

func RegisterRoutes(in RouteInputs) error {
	h := endpoint.New(in.Repository, in.Decisions, in.Cookies, in.JSON, in.Validator)
	h.Clock = in.Clock
	h.Bytes = in.RandomBytes
	h.Audit = in.Audit
	return h.Register(in.Routes)
}
