package greeting

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/composition/state"
)

func FixtureHTTP(out transport.Routes) error {
	if state.Mode == "incomplete-greeting" {
		return out.AddRoute(transport.Route{ID: "GET /", Method: "GET", Path: "/", OperationOwner: "hello", OperationName: "GET /", Handle: http.NotFoundHandler()})
	}
	return RegisterHTTP(out)
}
