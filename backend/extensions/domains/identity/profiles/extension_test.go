package profiles

import (
	"errors"
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles/internal/identity"
)

type deferredGuard struct{}

func (deferredGuard) Protect(_ bool, _ func(http.ResponseWriter), _ func(http.ResponseWriter, *http.Request, identity.Subject) (func(), bool)) http.HandlerFunc {
	return func(http.ResponseWriter, *http.Request) { panic("route executed during binding") }
}

type routeCapture struct {
	seen    map[string]bool
	failure error
}

func (r *routeCapture) AddRoute(v transport.Route) error {
	if v.Handle == nil || v.ID != v.Method+" "+v.Path || v.OperationOwner != "profiles" || v.OperationName != v.ID || r.seen[v.ID] {
		return errors.New("invalid profile operation")
	}
	r.seen[v.ID] = true
	return r.failure
}
func TestBindingContributesEachOperationWithoutReadingStorage(t *testing.T) {
	out := &routeCapture{seen: map[string]bool{}}
	bind := func() error {
		if err := BindRoutes(RouteInputs{Routes: out, Decisions: deferredGuard{}}); err != nil {
			return err
		}
		return BindViewRoutes(ViewInputs{Routes: out, Decisions: deferredGuard{}})
	}
	if err := bind(); err != nil || len(out.seen) != 14 {
		t.Fatalf("operations %v, error %v", out.seen, err)
	}
	if !out.seen["POST /user/self"] || !out.seen["GET /user/adminGetUserInfo"] {
		t.Fatal(out.seen)
	}
	out.seen = map[string]bool{}
	out.failure = errors.New("collection is sealed")
	if err := bind(); !errors.Is(err, out.failure) || len(out.seen) != 1 {
		t.Fatal(err, out.seen)
	}
}
