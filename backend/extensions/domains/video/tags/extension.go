package tags

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/httpapi"
)

type Repository = catalog.Store
type RouteInputs struct {
	Routes     transport.Routes
	Repository Repository
	Guard      httpapi.Guard
	Validation httpapi.Validator
	Patterns   httpapi.Patterns
	JSON       httpapi.JSON
}

func RegisterStoreHTTP(in RouteInputs) error {
	return (httpapi.Handler{Catalog: catalog.Catalog{Store: in.Repository, Patterns: in.Patterns}, JSON: in.JSON, Guard: in.Guard, Validator: in.Validation}).Register(in.Routes)
}
