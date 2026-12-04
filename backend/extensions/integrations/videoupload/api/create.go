package api

import "context"

// A nil byte count preserves a request whose source did not declare a decimal count.
// Metadata belongs to the caller and is passed through unchanged.
type UploadRequest = struct {
	ByteCount *int64
	Metadata  string
}
type UploadGrant = struct{ Destination string }
type Reservations interface {
	Reserve(context.Context, UploadRequest) (UploadGrant, error)
}
