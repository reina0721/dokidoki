package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/http"
)

type PurposeUploadSigner = httpapi.PurposeUploadSigner
type ModeratorPermission = httpapi.ModeratorPermission

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Guard         httpapi.Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	PurposeUpload PurposeUploadSigner
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Permissions   ModeratorPermission
}

func RegisterStoreHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
		PurposeUpload: in.PurposeUpload,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Permissions:   in.Permissions,
	}.Register(in.Routes)
}
