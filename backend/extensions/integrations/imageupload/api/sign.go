package api

import (
	"context"
	"time"
)

// Signer accepts the stable object name and expiry selected by the asset owner.
type Signer interface {
	CheckImage(context.Context) error
	SignImage(context.Context, string, time.Time) (string, error)
}
