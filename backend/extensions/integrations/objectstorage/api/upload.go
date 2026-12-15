package api

import (
	"context"
	"time"
)

// ImageSigner accepts the stable object name and expiry selected by the asset owner.
type ImageSigner interface {
	CheckImage(context.Context) error
	SignImage(context.Context, string, time.Time) (string, error)
}

// A nil byte count preserves a request whose source did not declare a decimal count.
// Metadata belongs to the caller and is passed through unchanged.
type VideoUploadRequest = struct {
	ByteCount *int64
	Metadata  string
}

type VideoUploadGrant = struct{ Destination string }

type VideoReservations interface {
	Reserve(context.Context, VideoUploadRequest) (VideoUploadGrant, error)
}
