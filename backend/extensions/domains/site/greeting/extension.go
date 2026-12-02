package greeting

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/greeting/internal"
)

func RegisterHTTP(out transport.Routes) error {
	for _, path := range []string{"/", "/02/koa/hello"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			name := method + " " + path
			if err := out.AddRoute(transport.Route{ID: name, Method: method, Path: path, OperationOwner: "hello", OperationName: name, Handle: http.HandlerFunc(internal.Hello)}); err != nil {
				return err
			}
		}
	}
	return nil
}
