//go:build mongodb

package datastoretest

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo"
)

func registerOptionalDrivers(t testing.TB, drivers datastore.DriverSink) {
	t.Helper()
	if err := datastoremongo.Register(datastoremongo.Inputs{Drivers: drivers, Probers: noopProberSink{}}); err != nil {
		t.Fatalf("register mongo driver: %v", err)
	}
}
