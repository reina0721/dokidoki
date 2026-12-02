// Package telemetry declares optional observation facets. Exporters own their
// resources and backend-specific lifecycles.
package telemetry

import "context"

type Attr struct{ Name, Value string }
type Tracer interface {
	Start(context.Context, string) (context.Context, func(error))
}
type Counter interface {
	Add(context.Context, int64, ...Attr)
}
