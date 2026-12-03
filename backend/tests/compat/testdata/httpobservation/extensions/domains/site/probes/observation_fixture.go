package probes

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

// This suite exercises the legacy dependency-only route projection, while the
// independently supervised probe test exercises Bind and its recovery worker.
type FixtureRoutesInputs struct {
	Routes      transport.Routes
	Observation *observationinputs.Instance
}

func FixtureRoutes(in FixtureRoutesInputs) error {
	checks := NewChecks()
	if err := checks.AddProbe(transport.Probe{ID: "fixture", Check: in.Observation.Ready}); err != nil {
		return err
	}
	return RegisterHTTP(in.Routes, checks)
}
