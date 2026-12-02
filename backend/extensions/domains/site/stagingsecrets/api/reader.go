// Package api defines the read capability required to serve staging secrets.
package api

import "context"

// Reader reports whether this deployment can read named secrets. An empty
// string may be present. The staging use case decodes and validates its contents.
type Reader interface {
	Configured() bool
	GetString(ctx context.Context, name string) (value string, present bool, err error)
}
