package nativeidentity_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

var (
	_ func(rbac.RoleSource, rbac.Database) (api.Permission, error) = rbac.RegisterPath
	_ func(transport.Routes, rbac.Ports) error                     = rbac.RegisterHTTP
)

type nativeGuard struct{}

func (nativeGuard) Protect(bool, func(http.ResponseWriter), func(http.ResponseWriter, *http.Request, api.Subject) (func(), bool)) http.HandlerFunc {
	return http.NotFound
}

type nativeRoutes map[string]bool

func (set nativeRoutes) AddRoute(r transport.Route) error {
	if set[r.ID] || r.Handle == nil || r.OperationOwner != "rbac" || r.ID != r.Method+" "+r.Path {
		return fmt.Errorf("invalid native route %q", r.ID)
	}
	set[r.ID] = true
	return nil
}

func TestRoleEmbedding(t *testing.T) {
	permission, err := rbac.RegisterPath(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if allowed, err := permission.AllowedPath(t.Context(), api.Subject{}, "/private"); allowed || err != nil {
		t.Fatalf("unidentified actor: %v, %v", allowed, err)
	}
	routes := nativeRoutes{}
	if err := rbac.RegisterHTTP(routes, rbac.Ports{Guard: nativeGuard{}}); err != nil || len(routes) != 9 {
		t.Fatalf("native RBAC routes: %v, %v", routes, err)
	}
}
