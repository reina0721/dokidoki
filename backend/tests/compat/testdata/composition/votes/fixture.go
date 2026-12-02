package votes

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
	"net/http"
)

func FixtureHTTP(out transport.Routes, p Ports) error {
	if state.Mode == "incomplete-business" {
		const key = "POST /video/upvote"
		return out.AddRoute(transport.Route{ID: key, Method: "POST", Path: "/video/upvote", OperationOwner: "video-vote", OperationName: key, Handle: http.NotFoundHandler()})
	}
	return RegisterHTTP(out, p)
}
