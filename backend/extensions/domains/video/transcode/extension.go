package transcode

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/transcode/internal/httpapi"
)

type Guard = httpapi.Guard
type VideoAccessReader = httpapi.VideoAccessReader
type Following = httpapi.Following

type HTTPInputs struct {
	Store        api.Store
	Videos       VideoAccessReader
	Enqueuer     jobs.Enqueuer
	Objects      objectstore.Store
	Guard        Guard
	Responder    transport.Responder
	Following    Following
	Entitlements entitlement.Evaluator
	Clock        clock.Source
	Random       io.Reader
	Admission    admission.Policy
	Audit        audit.Recorder
	Routes       transport.Routes
}

func RegisterHTTP(in HTTPInputs) error {
	return httpapi.Handlers{
		Store:        in.Store,
		Videos:       in.Videos,
		Enqueuer:     in.Enqueuer,
		Objects:      in.Objects,
		Guard:        in.Guard,
		Responder:    in.Responder,
		Following:    in.Following,
		Entitlements: in.Entitlements,
		Clock:        in.Clock,
		Random:       in.Random,
		Admission:    in.Admission,
		Audit:        in.Audit,
	}.Register(in.Routes)
}
