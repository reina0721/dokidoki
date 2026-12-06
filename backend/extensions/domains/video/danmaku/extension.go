package danmaku

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/danmaku/internal/http"
)

type RouteInputs struct {
	Routes    transport.Routes
	Store     api.Store
	Guard     httpapi.Guard
	Responder transport.Responder
	Admission admission.Policy
	Audit     audit.Recorder
	Clock     clock.Source
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:     in.Store,
		Guard:     in.Guard,
		Responder: in.Responder,
		Admission: in.Admission,
		Audit:     in.Audit,
		Clock:     in.Clock,
	}.Register(in.Routes)
}
