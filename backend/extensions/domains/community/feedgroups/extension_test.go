package feedgroups

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	httpapi "github.com/reina0721/dokidoki/backend/extensions/domains/community/feedgroups/internal/http"
	"net/http"
	"testing"
)

type dormantGuard struct{}

func (dormantGuard) Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, httpapi.Subject) (func(), bool)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) { panic("bound route executed") }
}

type routes map[string]transport.Route

func (s routes) AddRoute(r transport.Route) error { s[r.ID] = r; return nil }
func TestGroupBindingRetainsItsNineWireOperations(t *testing.T) {
	s := routes{}
	if err := RegisterStoreHTTP(RouteInputs{Routes: s, Guard: dormantGuard{}}); err != nil || len(s) != 9 {
		t.Fatal(err, len(s))
	}
	for id, r := range s {
		if r.OperationOwner != "feed-groups" || r.OperationName != id || r.Method+" "+r.Path != id || r.Handle == nil {
			t.Fatal(r)
		}
	}
}
