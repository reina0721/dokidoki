// Package secrets defines reads of logical resources in the selected deployment.
package secrets

import "context"

type Resource string

type State uint8

const (
	Unbound State = iota // No physical resource was configured for the requested purpose.
	Absent               // The provider returned no text for the bound resource.
	Present
)

type Text struct {
	State State
	Value string `json:"-"`
}
type Reader interface {
	Configured() bool
	ReadResource(context.Context, Resource) (Text, error)
}

// ResourceInfo describes one registered logical secret binding without ever carrying plaintext.
type ResourceInfo struct {
	Resource string `json:"resource"`
	Bound    bool   `json:"bound"`
	Driver   string `json:"driver"`
	Region   string `json:"region,omitempty"`
}

// Lister is an optional capability on secrets.Reader returning safe inventory metadata only.
type Lister interface {
	Inventory(ctx context.Context) (configured bool, driver string, region string, items []ResourceInfo)
}
