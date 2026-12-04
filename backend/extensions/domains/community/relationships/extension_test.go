package relationships

import (
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type routeIDs struct{ routes []transport.Route }

func (o *routeIDs) AddRoute(r transport.Route) error { o.routes = append(o.routes, r); return nil }

type passGuard struct{ requested bool }

func (g *passGuard) AllowTarget(http.ResponseWriter, *http.Request, struct {
	UUID string
	UID  *int64
}) bool {
	panic("registering routes executed the preflight")
}
func (g *passGuard) Protect(byUID bool, _ func(http.ResponseWriter), _ func(http.ResponseWriter, *http.Request, struct {
	UUID string
	UID  *int64
}) (func(), bool)) http.HandlerFunc {
	g.requested = !byUID
	return func(http.ResponseWriter, *http.Request) {}
}
func TestRelationshipRoutesRetainFeedOwnership(t *testing.T) {
	assertRelationshipRoutes(t, func(out *routeIDs, g *passGuard) error {
		if err := RegisterMutations(HTTPInputs{Routes: out, Guard: g}); err != nil {
			return err
		}
		return RegisterLists(ListInputs{Routes: out})
	})
}
func assertRelationshipRoutes(t *testing.T, register func(*routeIDs, *passGuard) error) {
	t.Helper()
	out, g := new(routeIDs), new(passGuard)
	if err := register(out, g); err != nil {
		t.Fatal(err)
	}
	want := []string{"POST /feed/following", "POST /feed/unfollowing", "GET /feed/stats", "GET /feed/following/list", "GET /feed/follower/list"}
	if len(out.routes) != len(want) || !g.requested {
		t.Fatalf("got %d routes, UUID guard %t", len(out.routes), g.requested)
	}
	for i, r := range out.routes {
		if r.ID != want[i] || r.ID != r.Method+" "+r.Path || r.OperationOwner != "feed" || r.OperationName != r.ID || r.Handle == nil {
			t.Errorf("route %d: %+v", i, r)
		}
	}
}

func TestBoundRelationshipServicesRetainFeedRoutes(t *testing.T) {
	assertRelationshipRoutes(t, func(out *routeIDs, guard *passGuard) error {
		changes, err := BindChanges(ChangesInputs{})
		if err != nil {
			return err
		}
		pages, err := BindPages(PagesInputs{})
		if err != nil {
			return err
		}
		if err = RegisterMutations(HTTPInputs{Routes: out, Changes: changes, Guard: guard}); err != nil {
			return err
		}
		return RegisterLists(ListInputs{Routes: out, Pages: pages})
	})
}
