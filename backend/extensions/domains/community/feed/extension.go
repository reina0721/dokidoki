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
type Ports struct {
	Database  Database
	Videos    Videos
	Profiles  Profiles
	Following Following
	Groups    Groups
	Identity  Identity
	Cookies   Cookies
	JSON      JSON
}

func RegisterHTTP(out transport.Routes, p Ports) error {
	const path = "/feed/getFeedContent"
	s := &store.Feed{Database: p.Database, Videos: p.Videos, Profiles: p.Profiles, Following: p.Following, Groups: p.Groups}
	h := httpapi.Handler(&content.Feed{Store: s, Identity: p.Identity}, p.Cookies, p.JSON)
	return out.AddRoute(transport.Route{ID: "GET " + path, Method: "GET", Path: path, OperationOwner: "feed", OperationName: "GET " + path, Handle: h})
}
