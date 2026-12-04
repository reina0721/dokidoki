package nativeidentity_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/profiles"
)

func TestProfileRouteComposition(t *testing.T) {
	capture := profileRoutes{}
	if err := profiles.BindRoutes(profiles.RouteInputs{Routes: capture, Decisions: nativeGuard{}}); err != nil {
		t.Fatal(err)
	}
	if err := profiles.BindViewRoutes(profiles.ViewInputs{Routes: capture, Decisions: nativeGuard{}}); err != nil || len(capture) != 14 {
		t.Fatalf("profile route registration: %v, %v", capture, err)
	}
}

type profileRoutes map[string]bool

func (p profileRoutes) AddRoute(r transport.Route) error {
	p[r.ID] = true
	return nil
}
