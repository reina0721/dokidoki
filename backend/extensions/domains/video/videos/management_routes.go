package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"log/slog"
)

type ManagementInputs struct {
	Routes       transport.Routes
	Writes       api.Publication
	ReviewQueue  publication.Queue
	Tags         publication.Snapshots
	Index        publication.Index
	Validation   publication.Validator
	Logger       *slog.Logger
	Guard        httpapi.ManagementGuard
	Cookies      httpapi.VideoCookies
	JSON         httpapi.VideoCodec
	Audit        audit.Recorder
	Clock        clock.Source
	IndexIntents publication.Intents
}

func BindManagementRoutes(in ManagementInputs) error {
	service := publication.Service{Intents: in.IndexIntents, Clock: in.Clock, Writes: in.Writes, Queue: in.ReviewQueue, Index: in.Index, Validation: in.Validation, Tags: in.Tags, NewPartID: in.Writes.NewPartID, Log: in.Logger, Audit: in.Audit}
	return (httpapi.ManagementHandlers{Service: service, Guard: in.Guard, Cookies: in.Cookies, JSON: in.JSON}).Register(in.Routes)
}
