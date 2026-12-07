package interactive

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/http"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/interactive/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type SetupInputs struct {
	Setups docconn.Preparations
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(persistence.Preparation())
}

type StoreInputs struct {
	Connection docconn.Connection
	Clock      clock.Source
}

func BindStore(in StoreInputs) (result api.Store, err error) {
	return &persistence.InteractiveStore{
		DB:    in.Connection,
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
