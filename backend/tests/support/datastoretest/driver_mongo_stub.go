//go:build !mongodb

package datastoretest

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func registerOptionalDrivers(testing.TB, datastore.DriverSink) {}
