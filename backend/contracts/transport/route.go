// Package transport declares the optional HTTP contribution protocol.
package transport

import (
	"context"
	"net/http"
	"strings"
)

type Route struct {
	ID, Method, Path              string
	OperationOwner, OperationName string
	Permission                    string
	// PATScope opts a user operation into one exact personal access token scope.
	PATScope  string
	Streaming bool
	Handle    http.Handler
}

type patScopeKey struct{}

// Dispatch binds the matched route's credential policy to this handler only.
func (r Route) Dispatch(ctx context.Context) context.Context {
	ctx = Dispatch(ctx, r.OperationOwner, r.OperationName)
	scope := r.PATScope
	if r.Permission != "" || r.Path == "/api/v1/admin" || strings.HasPrefix(r.Path, "/api/v1/admin/") {
		scope = ""
	}
	return context.WithValue(ctx, patScopeKey{}, scope)
}

// PATScope returns an empty scope for operations without an explicit grant.
func PATScope(ctx context.Context) string {
	scope, _ := ctx.Value(patScopeKey{}).(string)
	return scope
}

type Routes interface{ AddRoute(Route) error }

// FallbackErrorHandler handles router-level 404/405/501 responses when an
// HTTP policy provider (such as platform/webpolicy) is selected in the profile.
type FallbackErrorHandler struct {
	ID     string
	Handle func(w http.ResponseWriter, r *http.Request, status int, allowed []string)
}

type FallbackErrorHandlers interface {
	AddErrorHandler(FallbackErrorHandler) error
}

type cookieMutationKey struct{}

// CookieMutation declares an operation whose guarded action changes state.
// Owners attach it to actual mutations, including legacy methods, at registration.
func CookieMutation(next http.Handler) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), cookieMutationKey{}, true)))
	})
}

func IsCookieMutation(ctx context.Context) bool {
	v, _ := ctx.Value(cookieMutationKey{}).(bool)
	return v
}
