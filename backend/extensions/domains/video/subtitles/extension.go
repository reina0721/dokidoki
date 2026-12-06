package subtitles

import (
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/subtitles/internal/httpapi"
)

type Guard = httpapi.Guard
type VideoAccessReader = httpapi.VideoAccessReader
type BlockRelations = httpapi.BlockRelations
type Following = httpapi.Following
type PermissionChecker = httpapi.PermissionChecker

type HTTPInputs struct {
	Store       api.Store
	Videos      VideoAccessReader
	Objects     objectstore.Store
	Enqueuer    jobs.Enqueuer
	Guard       Guard
	Responder   transport.Responder
	Blocking    BlockRelations
	Following   Following
	Permissions PermissionChecker
	Admission   admission.Policy
	Audit       audit.Recorder
	Clock       clock.Source
	Random      io.Reader
	Routes      transport.Routes
}

func RegisterHTTP(in HTTPInputs) error {
	return httpapi.Handlers{
		Store:       in.Store,
		Videos:      in.Videos,
		Objects:     in.Objects,
		Enqueuer:    in.Enqueuer,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Blocking:    in.Blocking,
		Following:   in.Following,
		Permissions: in.Permissions,
		Admission:   in.Admission,
		Audit:       in.Audit,
		Clock:       in.Clock,
		Random:      in.Random,
	}.Register(in.Routes)
}
