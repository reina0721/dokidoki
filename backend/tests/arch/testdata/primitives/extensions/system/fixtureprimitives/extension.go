// Package fixtureprimitives supplies deterministic instance time and a failing
// entropy source exclusively to a separately generated test profile.
package fixtureprimitives

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"io"
	"net/http"
	"net/http/httptest"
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
func Register(cfg Settings) (clock.Source, clock.Waiter, entropy.Generator, io.Reader, error) {
	s := sources{cfg.At}
	return s, s, s, s, nil
}

type CookiePolicy interface {
	SetSession(http.ResponseWriter, string, time.Duration)
}

func Check(source clock.Source, cookies CookiePolicy) error {
	rec := httptest.NewRecorder()
	cookies.SetSession(rec, "fixture", time.Hour)
	cs := rec.Result().Cookies()
	if len(cs) != 1 || cs[0].Name != "dokidoki_session" || !cs[0].Expires.Equal(source.Now().Add(time.Hour)) {
		return errors.New("cookie did not use selected clock")
	}
	return nil
}
