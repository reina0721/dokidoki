// Package datastorepostgres registers the PostgreSQL DataStore driver and endpoint prober.
package datastorepostgres

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_postgres/internal/driver"
)

// Inputs holds passive contribution sinks injected during catalog assembly.
type Inputs struct {
	Drivers datastore.DriverSink
	Probers storage.ProberSink
}

// Register contributes the PostgreSQL DataStore driver plugin and storage endpoint prober.
func Register(in Inputs) error {
	if in.Drivers == nil && in.Probers == nil {
		return errors.New("integrations.datastore-postgres.driver requires at least one contribution sink")
	}
	if in.Drivers != nil {
		if err := in.Drivers.AddDriver(datastore.DriverPlugin{
			ID:      "postgresql",
			Drivers: []string{"postgresql", "postgres", "pg"},
			Open:    driver.Open,
			Probe:   driver.Probe,
		}); err != nil {
			return err
		}
	}
	if in.Probers != nil {
		if err := in.Probers.AddProber(storage.EndpointProber{
			ID:      "postgresql",
			Drivers: []string{"postgresql", "postgres", "pg"},
			Probe:   driver.Probe,
		}); err != nil {
			return err
		}
	}
	return nil
}
