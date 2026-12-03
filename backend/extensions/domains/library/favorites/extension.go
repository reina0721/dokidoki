package favorites

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/folders"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/internal/http"
)

type Repository = api.Repository
type RouteInputs struct {
	Lists     httpapi.ListWriter
	Routes    transport.Routes
	Store     Repository
	Accounts  folders.Accounts
	Cookies   httpapi.Cookies
	JSON      httpapi.JSON
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	service := folders.Service{Clock: in.Clock, Policy: in.Admission, Store: in.Store, Accounts: in.Accounts}
	return (httpapi.Handlers{Service: service, Cookies: in.Cookies, JSON: in.JSON, Lists: in.Lists}).Register(in.Routes)
}
