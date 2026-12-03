package feed

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/content"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/internal/http"
)

type Inputs struct {
	Routes    transport.Routes
	Pages     content.Reader
	Following content.Following
	Groups    content.Groups
	Identity  content.Identity
	Cookies   httpapi.Cookies
	JSON      httpapi.JSON
}

func RegisterHTTP(in Inputs) error {
	const path = "/feed/getFeedContent"
	s := &content.Feed{Pages: in.Pages, Following: in.Following, Groups: in.Groups, Identity: in.Identity}
	h := httpapi.Handler(s, in.Cookies, in.JSON)
	return in.Routes.AddRoute(transport.Route{ID: "GET " + path, Method: "GET", Path: path, OperationOwner: "feed", OperationName: "GET " + path, Handle: h})
}
