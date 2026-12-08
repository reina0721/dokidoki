package interactive

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/http"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/store"
)

type SetupInputs struct {
	Schemas datastore.SchemaSink
}

func RegisterSetup(in SetupInputs) error {
	if in.Schemas == nil {
		return errors.New("domains.interactive.setup requires datastore schema sink")
	}
	return in.Schemas.AddSchema(persistence.Schema())
}

type StoreInputs struct {
	Store datastore.Store
	Clock clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &persistence.InteractiveStore{
		Store: in.Store,
		Clock: in.Clock,
	}, nil
}

type RouteInputs struct {
	Routes    transport.Routes
	Store     api.Store
	Videos    httpapi.VideoAccessReader
	Following httpapi.Following
	Guard     httpapi.Guard
	Responder transport.Responder
	Admission admission.Policy
	Clock     clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Videos:    in.Videos,
		Following: in.Following,
		Guard:     in.Guard,
		Responder: in.Responder,
		Admission: in.Admission,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
