package probes

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

// The observation fixture controls readiness directly. BindHTTP and its
// supervised recovery worker are exercised by the independent probe test.
type FixtureRoutesInputs struct {
	Routes      transport.Routes
	Observation *observationinputs.Instance
}

func FixtureRoutes(in FixtureRoutesInputs) error {
	checks := NewChecks()
	if err := checks.AddProbe(transport.Probe{ID: "fixture", Check: in.Observation.Ready}); err != nil {
		return err
	}
	return registerRoutes(in.Routes, checks.check)
}
