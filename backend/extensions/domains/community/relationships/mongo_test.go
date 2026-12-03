//go:build !dokidoki_independent_store

package relationships

import "testing"

func TestNativeEmbeddingRetainsRelationshipRoutes(t *testing.T) {
	assertRelationshipRoutes(t, func(out *routeIDs, g *passGuard) error { return RegisterHTTP(out, Dependencies{Guard: g}) })
}
