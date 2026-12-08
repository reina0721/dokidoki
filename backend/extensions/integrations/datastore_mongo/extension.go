// Package datastoremongo registers the pluggable MongoDB DataStore driver and storage prober.
package datastoremongo

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo/internal/ctrlbackend"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo/internal/driver"
)

// Inputs carries the passive assembly sinks populated during unit registration.
type Inputs struct {
	Drivers datastore.DriverSink
	Probers storage.ProberSink
}

// Register contributes the driver plugin and connectivity prober without performing I/O.
func Register(in Inputs) error {
	if in.Drivers == nil && in.Probers == nil {
		return errors.New("missing datastore driver and prober sinks")
	}
	if in.Drivers != nil {
		if err := in.Drivers.AddDriver(driver.Plugin()); err != nil {
			return err
		}
	}
	if in.Probers != nil {
		if err := in.Probers.AddProber(driver.Prober()); err != nil {
			return err
		}
	}
	return nil
}

// ControlBackendInputs receives the controlconfig backend sink.
type ControlBackendInputs struct {
	Backends runtimecfg.BackendSink
}

// RegisterControlBackend contributes the optional cluster MongoDB ConfigStore backend.
func RegisterControlBackend(in ControlBackendInputs) error {
	if in.Backends == nil {
		return errors.New("missing controlconfig backend sink")
	}
	return in.Backends.AddBackend(runtimecfg.BackendPlugin{
		ID:      "mongodb",
		Drivers: []string{"mongodb", "mongo"},
		Open: func(ep storage.Endpoint) (runtimecfg.Backend, error) {
			return ctrlbackend.NewMongoBackend(ep), nil
		},
	})
}
