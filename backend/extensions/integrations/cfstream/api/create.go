package api

import (
	"context"
)

type Creator interface {
	Create(context.Context, string, string) (string, error)
}

// UploadRequest carries the decimal length and opaque metadata from the caller.
type UploadRequest = struct{ Length, Metadata string }
type UploadGrant = struct{ Location string }
type Reservations interface {
	Reserve(context.Context, UploadRequest) (UploadGrant, error)
}
