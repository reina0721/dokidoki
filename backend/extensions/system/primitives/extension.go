// Package primitives binds the system's wall clock and secure random sources.
package primitives

import (
	"context"
	"crypto/rand"
	"io"
	"time"

	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
)

type systemClock struct{}

func (systemClock) Now() time.Time                                  { return time.Now() }
func (systemClock) Wait(ctx context.Context, d time.Duration) error { return clock.Wait(ctx, nil, d) }

func RegisterClock() (clock.Source, clock.Waiter, error) {
	c := systemClock{}
	return c, c, nil
}

func RegisterRandom() (entropy.Generator, io.Reader, error) {
	return entropy.GenerateFunc(gonanoid.Generate), rand.Reader, nil
}
