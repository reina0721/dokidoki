// Package transport declares the optional HTTP contribution protocol.
package transport

import (
	"net/http"
)

type Route struct {
	ID, Method, Path              string
	OperationOwner, OperationName string
	Handle                        http.Handler
}

type Routes interface{ AddRoute(Route) error }
