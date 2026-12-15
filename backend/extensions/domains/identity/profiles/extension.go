package profiles

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/extlink"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/http"
)

type Operations = api.Store
type Guard = httpapi.Guard
type AvatarUploadSigner = httpapi.AvatarUploadSigner
type PurposeUploadSigner = httpapi.PurposeUploadSigner
type SafeHTTPClient = extlink.SafeFetcher
type GovernanceGuard = httpapi.GovernanceGuard

type RouteSettings struct {
	ServerRootURL string
}

func LoadRouteSettings(_ context.Context, section config.Section) (RouteSettings, error) {
	var rootURL string
	if section != nil {
		rootURL, _ = section.Lookup("SERVER_ROOT_URL")
	}
	return RouteSettings{ServerRootURL: strings.TrimSpace(rootURL)}, nil
}

type RouteInputs struct {
	Settings      RouteSettings
	Routes        transport.Routes
	Operations    Operations
	Accounts      AccountDirectory
	Names         api.Names
	Decisions     Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
	AvatarUpload  AvatarUploadSigner
	PurposeUpload PurposeUploadSigner
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	SafeHTTP      SafeHTTPClient
	Jobs          jobs.Enqueuer
	Governance    GovernanceGuard
}

func BindRoutes(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Operations,
		Names:         in.Names,
		Accounts:      in.Accounts,
		Guard:         in.Decisions,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
		AvatarUpload:  in.AvatarUpload,
		PurposeUpload: in.PurposeUpload,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		SafeHTTP:      in.SafeHTTP,
		Jobs:          in.Jobs,
		Governance:    in.Governance,
		ServerRootURL: in.Settings.ServerRootURL,
	}.Register(in.Routes)
}
