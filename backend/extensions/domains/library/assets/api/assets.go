// Package api describes reservation facts and decoupled media asset reference slots.
package api

import (
	"context"
	"errors"
	"time"
)

var (
	ErrOwnershipMismatch = errors.New("asset ownership mismatch")
	ErrInvalidByteCount  = errors.New("upload byte count must be positive")
)

// An image name is allocated before network I/O. The grant URL is only returned to the caller.
type ImageAdapter interface {
	CheckImage(context.Context) error
	SignImage(context.Context, string, time.Time) (string, error)
}

// Subject and entity use separate namespaces; for instance a numeric uploader ID and a profile UUID.
type Reservation struct {
	ID, Name, Owner, Purpose string
	DeclaredBytes            *int64
	Created, Expires         time.Time
}

// Valid reports whether the issuer has enough facts to start a durable reservation.
// Stream adapters cannot know the future provider identity or expiry at creation.
func (r Reservation) Valid() bool {
	return r.ID != "" && r.Owner != "" && r.Purpose != "" && !r.Created.IsZero() &&
		(r.Expires.IsZero() || r.Expires.After(r.Created)) &&
		(r.DeclaredBytes == nil || *r.DeclaredBytes >= 0)
}

type Journal interface {
	Reserve(context.Context, Reservation) error
	Finish(context.Context, string, bool) error
}
type References interface {
	// Attach idempotently binds one logical asset slot in assets' own store
	// (decoupled from the caller's database transaction and reconciled with orphan GC).
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}
