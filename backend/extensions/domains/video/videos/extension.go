package videos

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/http"
)

type RouteInputs struct {
	Routes      transport.Routes
	Store       api.Store
	Profiles    httpapi.ProfileCards
	Preferences httpapi.PreferencesReader
	Blocking    httpapi.ContentPolicy
	Relations   httpapi.BlockRelations
	Following   httpapi.Following
	History     httpapi.WatchRecorder
	Views       httpapi.ViewCounter
	Votes       httpapi.VoteSummary
	Search      httpapi.CandidateReader
	Covers      httpapi.CoverSigner
	Streams     httpapi.StreamReserver
	Guard       httpapi.Guard
	Responder   transport.Responder
	Audit       audit.Recorder
	Admission   admission.Policy
	Clock       clock.Source
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Store:       in.Store,
		Profiles:    in.Profiles,
		Preferences: in.Preferences,
		Blocking:    in.Blocking,
		Relations:   in.Relations,
		Following:   in.Following,
		History:     in.History,
		Views:       in.Views,
		Votes:       in.Votes,
		Search:      in.Search,
		Covers:      in.Covers,
		Streams:     in.Streams,
		Guard:       in.Guard,
		Responder:   in.Responder,
		Audit:       in.Audit,
		Admission:   in.Admission,
		Clock:       in.Clock,
	}.Register(in.Routes)
}
