package http

import (
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

func FixtureInstance() (*observationinputs.Instance, error) {
	return nil, errors.New("fixture instance missing")
}
func FixtureLogger(in *observationinputs.Instance) (*slog.Logger, error) { return in.Logger, nil }
func FixtureObserver(in *observationinputs.Instance) (telemetry.Observer, error) {
	return in.Observer, nil
}

type fixtureListener struct{ unit host.Unit }

func (s *fixtureListener) Add(u host.Unit) error { s.unit = u; return nil }

// Capture the same mux and listener unit as Register. Only test-supplied routes
// are added here; product route and layer contributions use the generated slots.
func FixtureHTTP(routes *Routes, layers *Layers, in *observationinputs.Instance, log *slog.Logger) error {
	for _, r := range in.Extra {
		if err := routes.AddRoute(r); err != nil {
			return err
		}
	}
	var sink fixtureListener
	if err := Register(&sink, Settings{Address: "127.0.0.1:0", TLSMode: "proxy"}, routes, layers, log); err != nil {
		return err
	}
	mux, err := routes.Build(layers)
	if err == nil {
		in.Handler, in.Listener = mux, sink.unit
	}
	return err
}
func FixtureJSON(in *observationinputs.Instance, body observationinputs.JSON) error {
	if in.UseJSON != nil {
		in.UseJSON(body)
	}
	return nil
}
