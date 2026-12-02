package greeting

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type recorder []transport.Route

func (r *recorder) AddRoute(v transport.Route) error { *r = append(*r, v); return nil }
func TestExplicitGreetingAndHEAD(t *testing.T) {
	var rs recorder
	if err := RegisterHTTP(&rs); err != nil {
		t.Fatal(err)
	}
	var methods []string
	for _, route := range rs {
		if route.OperationOwner != "hello" || route.OperationName != route.Method+" "+route.Path {
			t.Fatal(route)
		}
		methods = append(methods, route.OperationName)
		w := httptest.NewRecorder()
		route.Handle.ServeHTTP(w, httptest.NewRequest(route.Method, route.Path+"?something=Beautiful", nil))
		if w.Code != 200 || w.Body.String() != "Hello Beautiful World" {
			t.Fatal(route.ID, w.Code, w.Body.String())
		}
	}
	if !slices.Equal(methods, []string{"GET /", "HEAD /", "GET /02/koa/hello", "HEAD /02/koa/hello"}) {
		t.Fatal(methods)
	}
}
