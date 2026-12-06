package feed

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/http"
)

type FollowingAuthors = httpapi.FollowingAuthors
type GroupAuthors = httpapi.GroupAuthors
type AuthorVideos = httpapi.AuthorVideos
type MomentAuthorFeed = httpapi.MomentAuthorFeed
type ProfileCards = httpapi.ProfileCards
type ContentPolicy = httpapi.ContentPolicy
type Guard = httpapi.Guard

type RouteInputs struct {
	Routes    transport.Routes
	Following FollowingAuthors
	Groups    GroupAuthors
	Videos    AuthorVideos
	Moments   MomentAuthorFeed
	Profiles  ProfileCards
	Blocking  ContentPolicy
	Guard     Guard
	Responder transport.Responder
}

func RegisterHTTP(in RouteInputs) error {
	return httpapi.Handlers{
		Following: in.Following,
		Groups:    in.Groups,
		Videos:    in.Videos,
		Moments:   in.Moments,
		Profiles:  in.Profiles,
		Blocking:  in.Blocking,
		Guard:     in.Guard,
		Responder: in.Responder,
	}.Register(in.Routes)
}
