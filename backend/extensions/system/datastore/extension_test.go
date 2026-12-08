package datastore_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	datastoreport "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/system/datastore"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type unitSink struct {
	units []host.Unit
}

func (u *unitSink) Add(unit host.Unit) error {
	u.units = append(u.units, unit)
	return nil
}

type probeSink struct {
	probes []storageport.ReadinessProbe
}

func (p *probeSink) AddProbe(probe storageport.ReadinessProbe) error {
	p.probes = append(p.probes, probe)
	return nil
}

type slotReporterSink struct {
	reporters []storageport.SlotStatusReporter
}

func (s *slotReporterSink) AddSlotReporter(rep storageport.SlotStatusReporter) error {
	s.reporters = append(s.reporters, rep)
	return nil
}

type stubBackend struct {
	ep          storageport.Endpoint
	ensuredCols []string
	closed      atomic.Bool
	mu          sync.Mutex
}

func (b *stubBackend) DriverName() string { return b.ep.Driver }
func (b *stubBackend) EndpointID() string { return b.ep.ID }
func (b *stubBackend) EnsureCollection(_ context.Context, spec datastoreport.CollectionSpec) error {
	b.mu.Lock()
	b.ensuredCols = append(b.ensuredCols, spec.Name)
	b.mu.Unlock()
	return nil
}
func (b *stubBackend) Collection(_, _ string) datastoreport.Collection { return nil }
func (b *stubBackend) WithinTx(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}
func (b *stubBackend) NextSequence(context.Context, string, string, int64) (int64, error) {
	return 1, nil
}
func (b *stubBackend) EnsureSequenceAtLeast(_ context.Context, _, _ string, floor int64) (int64, error) {
	return floor, nil
}
func (b *stubBackend) Inspect(_ context.Context, name string) (datastoreport.CollectionStats, error) {
	return datastoreport.CollectionStats{Name: name}, nil
}
func (b *stubBackend) ListCollections(context.Context) ([]string, error) { return nil, nil }
func (b *stubBackend) ScanCollection(context.Context, string, int, func([]datastoreport.RawDoc) error) error {
	return nil
}
func (b *stubBackend) UpsertRawBatch(context.Context, string, []datastoreport.RawDoc) error {
	return nil
}
func (b *stubBackend) Ping(context.Context) error { return nil }
func (b *stubBackend) Close(context.Context) error {
	b.closed.Store(true)
	return nil
}

func TestExtensionManifestValid(t *testing.T) {
	raw, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var m spi.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal extension.json: %v", err)
	}
	if m.Format != spi.NamedFormat || m.ID != "system.datastore" || len(m.Units) != 2 {
		t.Fatalf("unexpected manifest header: %+v", m)
	}
	u := m.Units[0]
	if u.ID != "system.datastore.coordinator" || u.Register != "Register" {
		t.Fatalf("unexpected unit declaration: %+v", u)
	}
	if err := u.ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings failed: %v", err)
	}
	for _, need := range u.Requires {
		if need.Optional && need.Fallback == "" {
			t.Fatalf("optional require %q missing explicit fallback", need.Name)
		}
	}
}

func TestRegisterHostLifecycleAndRegistry(t *testing.T) {
	top := storageport.Topology{
		Version:     1,
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"primary": {
				ID:       "primary",
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     ":memory:",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "primary",
			Default: "primary",
		},
	}

	var opened *stubBackend
	drivers := datastore.NewDrivers()
	if err := drivers.AddDriver(datastoreport.DriverPlugin{
		ID:      "stub.sqlite",
		Drivers: []string{"sqlite"},
		Open: func(_ context.Context, ep storageport.Endpoint) (datastoreport.Backend, error) {
			opened = &stubBackend{ep: ep}
			return opened, nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	var seedOrder []string
	schemas := datastore.NewSchemas()
	scopeA := spi.ConsumerScope{ManifestID: "domains.alpha", Group: "core"}
	scopeB := spi.ConsumerScope{ManifestID: "domains.beta", Group: "core"}
	if err := schemas.AddScopedSchema(scopeB, datastoreport.SchemaSpec{
		ID:          "beta.v1",
		Order:       20,
		Collections: []datastoreport.CollectionSpec{{Name: "beta_docs"}},
		Seed: func(_ context.Context, st datastoreport.Store) error {
			seedOrder = append(seedOrder, "beta:"+st.Owner())
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := schemas.AddScopedSchema(scopeA, datastoreport.SchemaSpec{
		ID:          "alpha.v1",
		Order:       10,
		Collections: []datastoreport.CollectionSpec{{Name: "alpha_docs"}},
		Seed: func(_ context.Context, st datastoreport.Store) error {
			seedOrder = append(seedOrder, "alpha:"+st.Owner())
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	units := &unitSink{}
	probes := &probeSink{}
	reporters := &slotReporterSink{}

	out, err := datastore.Register(datastore.Inputs{
		Units:         units,
		Topology:      storageport.NewRouter(top),
		Drivers:       drivers,
		Schemas:       schemas,
		Probes:        probes,
		SlotReporters: reporters,
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	// Register must do zero I/O!
	if opened != nil {
		t.Fatal("Register unexpectedly opened backend before Init")
	}
	if len(units.units) != 1 || len(probes.probes) != 1 || len(reporters.reporters) != 1 {
		t.Fatalf("unexpected registrations: units=%d probes=%d reporters=%d", len(units.units), len(probes.probes), len(reporters.reporters))
	}
	if probes.probes[0].ID != "datastore" || reporters.reporters[0].ID != "datastore" {
		t.Fatalf("unexpected contribution IDs: probe=%q reporter=%q", probes.probes[0].ID, reporters.reporters[0].ID)
	}

	// Bind store before Init (as catalog_gen.go does during registration).
	storeA, err := out.BindStore(scopeA)
	if err != nil {
		t.Fatalf("BindStore: %v", err)
	}
	if storeA.Owner() != "domains.alpha" {
		t.Fatalf("storeA.Owner() = %q, want domains.alpha", storeA.Owner())
	}

	app, err := host.New(host.Plan{Units: units.units}, host.Options{})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}

	// Verify schemas ran in sorted (Order, Suborder, ID) order.
	if !slices.Equal(opened.ensuredCols, []string{"alpha_docs", "beta_docs"}) {
		t.Fatalf("ensured collections order = %v, want [alpha_docs beta_docs]", opened.ensuredCols)
	}
	if !slices.Equal(seedOrder, []string{"alpha:domains.alpha", "beta:domains.beta"}) {
		t.Fatalf("seed order = %v, want [alpha:domains.alpha beta:domains.beta]", seedOrder)
	}

	// Verify Probe, SlotReporter, and Registry.
	if err := probes.probes[0].Check(t.Context()); err != nil {
		t.Fatalf("readiness probe failed: %v", err)
	}
	statuses := reporters.reporters[0].Report()
	if len(statuses) != 2 {
		t.Fatalf("expected 2 reported slots, got %+v", statuses)
	}

	activeStores := out.Registry.ActiveStores()
	if len(activeStores) != 2 {
		t.Fatalf("ActiveStores() = %d, want 2", len(activeStores))
	}
	onDemand, err := out.Registry.StoreForScope(spi.ConsumerScope{ManifestID: "system.eventbus"})
	if err != nil || onDemand.StoreID() != "primary" {
		t.Fatalf("StoreForScope(system.eventbus) = %v, %v", onDemand, err)
	}
	if out.Migrator == nil {
		t.Fatal("Migrator output is nil")
	}

	// Stopping host.App must run Quiesce + res.Defer and close backend cleanly.
	if err := app.Stop(t.Context()); err != nil {
		t.Fatalf("app.Stop: %v", err)
	}
	if !opened.closed.Load() {
		t.Fatal("backend was not closed during host.App.Stop")
	}
}
