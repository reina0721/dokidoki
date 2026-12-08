// Package datastoresqlite provides the pluggable SQLite DataStore driver and endpoint prober.
package datastoresqlite

import (
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_sqlite/internal/driver"
)

// Inputs carries the driver and prober contribution sinks bound by the catalog.
type Inputs struct {
	Drivers datastore.DriverSink
	Probers storage.ProberSink
}

// Register contributes the SQLite DataStore driver and endpoint prober.
func Register(in Inputs) error {
	if in.Drivers == nil {
		return errors.New("integrations.datastore-sqlite.driver requires datastore.drivers sink")
	}
	if in.Probers == nil {
		return errors.New("integrations.datastore-sqlite.driver requires storage.probers sink")
	}
	if err := in.Drivers.AddDriver(datastore.DriverPlugin{
		ID:      "sqlite",
		Drivers: []string{"sqlite", "sqlite3"},
		Open:    driver.Open,
		Probe:   driver.Probe,
	}); err != nil {
		return err
	}
	return in.Probers.AddProber(storage.EndpointProber{
		ID:      "sqlite",
		Drivers: []string{"sqlite", "sqlite3"},
		Probe:   driver.Probe,
	})
}
