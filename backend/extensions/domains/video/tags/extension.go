package tags

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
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

type ProjectionInputs struct{ IDs entropy.EmbeddedIDs }

func BindSnapshots(in ProjectionInputs) (result api.Snapshots, err error) {
	return catalog.Snapshots{IDs: in.IDs}, nil
}

type RepositoryInputs struct {
	Storage   catalog.RawStore
	Snapshots api.Snapshots
	Settings  SearchSettings
	Observer  telemetry.Observer
	Clock     clock.Source
}

func BindRepository(in RepositoryInputs) (result Repository, err error) {
	return catalog.Repository{Raw: in.Storage, Snapshots: in.Snapshots, Clock: in.Clock, Observer: in.Observer, SearchTimeout: in.Settings.Timeout}, nil
}
