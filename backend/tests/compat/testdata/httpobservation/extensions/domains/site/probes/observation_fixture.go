package probes

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/tests/observationinputs"
)

// This suite exercises the legacy dependency-only route projection, while the
// independently supervised probe test exercises Bind and its recovery worker.
func FixtureRoutes(out transport.Routes, in *observationinputs.Instance) error {
	checks := NewChecks()
	if err := checks.AddProbe(transport.Probe{ID: "fixture", Check: in.Ready}); err != nil {
		return err
	}
	return RegisterHTTP(out, checks)
}
