package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/geoip"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/http"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
)

type RouteInputs struct {
	Routes        transport.Routes
	Store         api.Store
	Profiles      httpapi.ProfileCards
	Preferences   httpapi.PreferencesReader
	Privacy       httpapi.InteractionPrivacyReader
	Blocking      httpapi.ContentPolicy
	Relations     httpapi.BlockRelations
	Following     httpapi.Following
	Entitlements  entitlement.Evaluator
	Disclosures   httpapi.DisclosureReader
	Tags          httpapi.TagResolver
	History       httpapi.WatchRecorder
	Views         httpapi.ViewCounter
	Votes         httpapi.VoteSummary
	Search        httpapi.CandidateReader
	Covers        httpapi.CoverSigner
	Streams       httpapi.StreamReserver
	PeerExtractor geoip.PeerExtractor
	GeoIP         geoip.Lookup
	Guard         httpapi.Guard
	Responder     transport.Responder
	Audit         audit.Recorder
	Admission     admission.Policy
	Clock         clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:         in.Store,
		Profiles:      in.Profiles,
		Preferences:   in.Preferences,
		Privacy:       in.Privacy,
		Blocking:      in.Blocking,
		Relations:     in.Relations,
		Following:     in.Following,
		Entitlements:  in.Entitlements,
		Disclosures:   in.Disclosures,
		Tags:          in.Tags,
		History:       in.History,
		Views:         in.Views,
		Votes:         in.Votes,
		Search:        in.Search,
		Covers:        in.Covers,
		Streams:       in.Streams,
		PeerExtractor: in.PeerExtractor,
		GeoIP:         in.GeoIP,
		Guard:         in.Guard,
		Responder:     in.Responder,
		Audit:         in.Audit,
		Admission:     in.Admission,
		Clock:         in.Clock,
	}.Register(in.Routes)
}

type ExtendedRouteInputs struct {
	Routes       transport.Routes
	Store        api.Store
	Profiles     httpapi.ProfileCards
	Accounts     httpapi.AccountDirectory
	Privacy      httpapi.InteractionPrivacyReader
	Blocking     httpapi.ContentPolicy
	Relations    httpapi.BlockRelations
	Following    httpapi.Following
	Entitlements entitlement.Evaluator
	Disclosures  httpapi.DisclosureReader
	Guard        httpapi.Guard
	Responder    transport.Responder
	Admission    admission.Policy
	Clock        clock.Source
}

func RegisterExtendedHTTP(in ExtendedRouteInputs) error {
	if vs, ok := in.Store.(*persistence.VideoStore); ok && in.Accounts != nil {
		vs.SetAccountDirectory(in.Accounts)
	}
	return httpapi.ExtendedHandlers{
		Store:        in.Store,
		Profiles:     in.Profiles,
		Accounts:     in.Accounts,
		Privacy:      in.Privacy,
		Blocking:     in.Blocking,
		Relations:    in.Relations,
		Following:    in.Following,
		Entitlements: in.Entitlements,
		Disclosures:  in.Disclosures,
		Guard:        in.Guard,
		Responder:    in.Responder,
		Admission:    in.Admission,
		Clock:        in.Clock,
	}.Register(in.Routes)
}
