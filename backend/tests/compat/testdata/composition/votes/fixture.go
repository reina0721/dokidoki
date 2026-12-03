package votes

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func FixtureHTTP(in RouteInputs) error {
	if state.Mode == "incomplete-business" {
		const key = "POST /video/upvote"
		return in.Routes.AddRoute(transport.Route{ID: key, Method: "POST", Path: "/video/upvote", OperationOwner: "video-vote", OperationName: key, Handle: http.NotFoundHandler()})
	}
	return RegisterStoreHTTP(in)
}
