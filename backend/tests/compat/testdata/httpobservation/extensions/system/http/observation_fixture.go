package http

import (
	"errors"
	"log/slog"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

func FixtureInstance() (instance *observationinputs.Instance, err error) {
	return nil, errors.New("fixture instance missing")
}
func FixtureLogger(in *observationinputs.Instance) (logger *slog.Logger, err error) {
	return in.Logger, nil
}
func FixtureObserver(in *observationinputs.Instance) (observer telemetry.Observer, err error) {
	return in.Observer, nil
}

type fixtureListener struct{ unit host.Unit }

func (s *fixtureListener) Add(u host.Unit) error { s.unit = u; return nil }

type DispatchInputs struct {
	Routes   *Routes
	Layers   *Layers
	Instance *observationinputs.Instance
	Logger   *slog.Logger
}

// Capture the product listener after its generated slots collect all routes and layers.
func FixtureHTTP(in DispatchInputs) error {
	for _, r := range in.Instance.Extra {
		if err := in.Routes.AddRoute(r); err != nil {
			return err
		}
	}
	var sink fixtureListener
	if err := Bind(Inputs{Units: &sink, Settings: Settings{Address: "127.0.0.1:0", TLSMode: "proxy"}, Routes: in.Routes, Layers: in.Layers, Logger: in.Logger}); err != nil {
		return err
	}
	mux, err := in.Routes.Build(in.Layers)
	if err == nil {
		in.Instance.Handler, in.Instance.Listener = mux, sink.unit
	}
	return err
}

type JSONInputs struct {
	Instance *observationinputs.Instance
	Body     observationinputs.JSON
}

func FixtureJSON(in JSONInputs) error {
	if in.Instance.UseJSON != nil {
		in.Instance.UseJSON(in.Body)
	}
	return nil
}
