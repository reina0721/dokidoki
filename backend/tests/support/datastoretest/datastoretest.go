// Package datastoretest provides an isolated, zero-Docker-by-default multi-engine
// datastore.Store test harness backed by real system/datastore EpochPools and real
// pluggable drivers (SQLite by default; MongoDB or PostgreSQL when configured via
// DOKIDOKI_TEST_DATASTORE_DRIVER).
package datastoretest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_mongo"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_postgres"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_sqlite"
	sysds "github.com/reina0721/dokidoki/backend/extensions/system/datastore"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// ScopedSchema binds a SchemaSpec to a specific extension ConsumerScope.
type ScopedSchema struct {
	Scope  spi.ConsumerScope
	Schema datastore.SchemaSpec
}

type noopProbeSink struct{}

func (noopProbeSink) AddProbe(storage.ReadinessProbe) error { return nil }

type noopProberSink struct{}

func (noopProberSink) AddProber(storage.EndpointProber) error { return nil }

type noopSlotReporterSink struct{}

func (noopSlotReporterSink) AddSlotReporter(storage.SlotStatusReporter) error { return nil }

type unitCollector struct{ units []host.Unit }

func (u *unitCollector) Add(unit host.Unit) error {
	u.units = append(u.units, unit)
	return nil
}

// NewStore opens an isolated real datastore.Store for owner, ensures all schemas,
// and registers automatic cleanup on t.Cleanup. By default uses pure-Go embedded
// SQLite inside t.TempDir() (zero external dependencies). Set
// DOKIDOKI_TEST_DATASTORE_DRIVER=mongodb (+ DOKIDOKI_TEST_MONGODB_URI) or
// DOKIDOKI_TEST_DATASTORE_DRIVER=postgresql (+ DOKIDOKI_TEST_POSTGRES_URI) to
// execute the exact same suite against MongoDB or PostgreSQL.
func NewStore(t testing.TB, owner string, schemas ...datastore.SchemaSpec) datastore.Store {
	t.Helper()
	if strings.TrimSpace(owner) == "" {
		owner = "test.domain"
	}
	scope := spi.ConsumerScope{
		UnitID:     owner + ".store",
		ManifestID: owner,
		Group:      "test",
	}
	scoped := make([]ScopedSchema, len(schemas))
	for i, s := range schemas {
		scoped[i] = ScopedSchema{Scope: scope, Schema: s}
	}
	stores := NewStores(t, []spi.ConsumerScope{scope}, scoped...)
	return stores[owner]
}

// NewStores opens one shared physical Backend through system/datastore and binds
// isolated per-owner datastore.Store proxies for each scope in scopes.
func NewStores(t testing.TB, scopes []spi.ConsumerScope, schemas ...ScopedSchema) map[string]datastore.Store {
	t.Helper()
	return NewStoresAtEndpoint(t, testEndpoint(t), scopes, schemas...)
}

// OpenEndpoint opens a datastore.Store bound to a caller-specified storage.Endpoint
// (for example a running server's data.db or audit.db SQLite file or MongoDB URI)
// and registers automatic shutdown via t.Cleanup.
func OpenEndpoint(t testing.TB, owner string, ep storage.Endpoint, schemas ...datastore.SchemaSpec) datastore.Store {
	t.Helper()
	if strings.TrimSpace(owner) == "" {
		owner = "test.inspector"
	}
	scope := spi.ConsumerScope{
		UnitID:     owner + ".store",
		ManifestID: owner,
		Group:      "test",
	}
	scoped := make([]ScopedSchema, len(schemas))
	for i, s := range schemas {
		scoped[i] = ScopedSchema{Scope: scope, Schema: s}
	}
	stores := NewStoresAtEndpoint(t, ep, []spi.ConsumerScope{scope}, scoped...)
	return stores[owner]
}

// NewStoresAtEndpoint opens one physical Backend at ep through system/datastore
// and binds isolated per-owner datastore.Store proxies for each scope in scopes.
func NewStoresAtEndpoint(t testing.TB, ep storage.Endpoint, scopes []spi.ConsumerScope, schemas ...ScopedSchema) map[string]datastore.Store {
	t.Helper()
	top := storage.Topology{
		ClusterMode: storage.ClusterSingleNode,
		Stores:      map[string]storage.Endpoint{ep.ID: ep},
		Bindings: storage.Bindings{
			Config:  ep.ID,
			Default: ep.ID,
			Jobs:    ep.ID,
			Audit:   ep.ID,
		},
	}
	router := storage.NewRouter(top)

	drivers := sysds.NewDrivers()
	if err := datastoresqlite.Register(datastoresqlite.Inputs{Drivers: drivers, Probers: noopProberSink{}}); err != nil {
		t.Fatalf("register sqlite driver: %v", err)
	}
	if err := datastorepostgres.Register(datastorepostgres.Inputs{Drivers: drivers, Probers: noopProberSink{}}); err != nil {
		t.Fatalf("register postgres driver: %v", err)
	}
	if err := datastoremongo.Register(datastoremongo.Inputs{Drivers: drivers, Probers: noopProberSink{}}); err != nil {
		t.Fatalf("register mongo driver: %v", err)
	}

	schemaSink := sysds.NewSchemas()
	for _, sc := range schemas {
		if err := schemaSink.AddScopedSchema(sc.Scope, sc.Schema); err != nil {
			t.Fatalf("add schema %q: %v", sc.Schema.ID, err)
		}
	}

	units := &unitCollector{}
	out, err := sysds.Register(sysds.Inputs{
		Units:         units,
		Topology:      router,
		Drivers:       drivers,
		Schemas:       schemaSink,
		Probes:        noopProbeSink{},
		SlotReporters: noopSlotReporterSink{},
	})
	if err != nil {
		t.Fatalf("register system.datastore: %v", err)
	}

	bound := make(map[string]datastore.Store, len(scopes))
	for _, sc := range scopes {
		st, err := out.BindStore(sc)
		if err != nil {
			t.Fatalf("bind store for %q: %v", sc.ManifestID, err)
		}
		bound[sc.ManifestID] = st
	}

	app, err := host.New(host.Plan{Units: units.units}, host.Options{})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	ctx := context.Background()
	if err := app.Start(ctx); err != nil {
		t.Fatalf("start datastore harness (%s): %v", ep.Driver, err)
	}
	t.Cleanup(func() {
		_ = app.Stop(context.Background())
	})
	return bound
}

func testEndpoint(t testing.TB) storage.Endpoint {
	t.Helper()
	drv := strings.ToLower(strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_DATASTORE_DRIVER")))
	switch drv {
	case "mongo", "mongodb":
		uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_MONGODB_URI"))
		if uri == "" {
			t.Fatalf("DOKIDOKI_TEST_DATASTORE_DRIVER=mongodb requires DOKIDOKI_TEST_MONGODB_URI")
		}
		dbName := fmt.Sprintf("dk_test_%s", datastore.NewID()[:12])
		return storage.Endpoint{
			ID:       "test_mongo",
			Driver:   "mongodb",
			Kind:     storage.KindDocument,
			Locality: storage.LocalityNetworkShared,
			URI:      uri,
			Database: dbName,
		}
	case "postgres", "postgresql", "pg":
		uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
		if uri == "" {
			t.Fatalf("DOKIDOKI_TEST_DATASTORE_DRIVER=postgresql requires DOKIDOKI_TEST_POSTGRES_URI")
		}
		return storage.Endpoint{
			ID:       "test_pg",
			Driver:   "postgresql",
			Kind:     storage.KindRelational,
			Locality: storage.LocalityNetworkShared,
			URI:      uri,
		}
	default:
		return storage.Endpoint{
			ID:       "test_sqlite",
			Driver:   "sqlite",
			Kind:     storage.KindRelational,
			Locality: storage.LocalityEmbeddedLocal,
			Path:     filepath.Join(t.TempDir(), "test.db"),
		}
	}
}
