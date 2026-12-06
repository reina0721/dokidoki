package history

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/library/history/internal/http"
)

type Writer = api.Writer
type Reader = api.Reader
type ProgressStore = api.ProgressStore
type WatchLaterStore = api.WatchLaterStore
type ConsumptionStore = api.ConsumptionStore
type PreferencesReader = httpapi.PreferencesReader
type VideoResolver = httpapi.VideoResolver
type Guard = httpapi.Guard
type ListGuard = httpapi.ListGuard

type RouteInputs struct {
	Routes      transport.Routes
	Writer      Writer
	Reader      Reader
	Progress    ProgressStore
	WatchLater  WatchLaterStore
	Consumption ConsumptionStore
	RuntimeCfg  runtimecfg.Reader
	Preferences PreferencesReader
	Videos      VideoResolver
	Guard       Guard
	Responder   transport.Responder
	Lists       ListGuard
	Admission   admission.Policy
	Clock       clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Writer:      in.Writer,
		Reader:      in.Reader,
		Progress:    in.Progress,
		WatchLater:  in.WatchLater,
		Consumption: in.Consumption,
		RuntimeCfg:  in.RuntimeCfg,
		Preferences: in.Preferences,
		Videos:      in.Videos,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Lists:       in.Lists,
		Admission:   in.Admission,
		Clock:       in.Clock,
	}.Register(in.Routes)
}
