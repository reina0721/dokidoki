// Package operation carries immutable execution identity independently of a host.
package operation

type Info struct {
	Owner, Name              string
	CorrelationID, TraceLink string
}
