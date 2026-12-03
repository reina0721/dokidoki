package feed

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/store"
)

type Database = store.Database
type Videos = store.Videos
type Profiles = store.Profiles
type Following = store.Following
type Groups = store.Groups
type Identity = content.Identity
type Cookies = httpapi.Cookies
type JSON = httpapi.JSON
type Inputs struct {
	Routes    transport.Routes
	Database  Database
	Videos    Videos
	Profiles  Profiles
	Following Following
	Groups    Groups
	Identity  Identity
	Cookies   Cookies
	JSON      JSON
}

func RegisterHTTP(in Inputs) error {
	const path = "/feed/getFeedContent"
	s := &store.Feed{Database: in.Database, Videos: in.Videos, Profiles: in.Profiles, Following: in.Following, Groups: in.Groups}
	h := httpapi.Handler(&content.Feed{Store: s, Identity: in.Identity}, in.Cookies, in.JSON)
	return in.Routes.AddRoute(transport.Route{ID: "GET " + path, Method: "GET", Path: path, OperationOwner: "feed", OperationName: "GET " + path, Handle: h})
}
