// Package fixtureprimitives supplies deterministic instance time and a failing
// entropy source exclusively to a separately generated test profile.
package fixtureprimitives

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"io"
	"time"
)

type Settings struct{ At time.Time }

func Load(ctx context.Context, s config.Section) (Settings, error) {
	raw, _ := s.Lookup("FIXTURE_WALL_TIME")
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return Settings{}, errors.New("test clock unavailable")
	}
	return Settings{at}, ctx.Err()
}

type sources struct{ at time.Time }

func (s sources) Now() time.Time                                { return s.at }
func (sources) Wait(ctx context.Context, d time.Duration) error { return clock.Wait(ctx, nil, d) }
func (sources) Generate(string, int) (string, error) {
	return "", errors.New("fixture entropy unavailable")
}
func (sources) Read([]byte) (int, error) { return 0, errors.New("fixture entropy unavailable") }
func Register(cfg Settings) (clock.Source, clock.Waiter, entropy.Generator, io.Reader, entropy.EmbeddedIDs, error) {
	s := sources{cfg.At}
	// Embedded wire IDs are independent of the intentionally failing credential entropy.
	ids, err := entropy.NewEmbeddedSequence(s, rand.Reader)
	return s, s, s, s, ids, err
}
