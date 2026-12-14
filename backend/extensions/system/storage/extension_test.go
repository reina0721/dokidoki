package storage_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	storageext "github.com/reina0721/dokidoki/backend/extensions/system/storage"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type stubUnitSink struct {
	units []host.Unit
}

func (s *stubUnitSink) Add(u host.Unit) error {
	s.units = append(s.units, u)
	return nil
}

type stubSchemaSink struct {
	specs []runtimecfg.SchemaSpec
}

func (s *stubSchemaSink) AddSchema(spec runtimecfg.SchemaSpec) error {
	s.specs = append(s.specs, spec)
	return nil
}

type stubReader struct{}

func (stubReader) GetRaw(context.Context, string) ([]byte, int64, bool, error) {
	return nil, 0, false, nil
}

func TestManifestDeclaresFourAcyclicUnitsAndResolvesProfiles(t *testing.T) {
	var storageManifest spi.Manifest
	if err := manifestfile.Read(filepath.Join(".", "extension.json"), &storageManifest); err != nil {
		t.Fatalf("read storage extension.json: %v", err)
	}
	if len(storageManifest.Units) != 4 {
		t.Fatalf("expected 4 units in system.storage, got %d", len(storageManifest.Units))
	}

	// 1. Minimal profile without controlconfig resolves cleanly (no orphan runtimecfg.schemas contribution).
	minRes, err := assemble.Resolve(spi.Profile{
		Format:   spi.Format,
		ID:       "storage-minimal",
		Selected: []string{"system.storage.router", "system.storage.readiness"},
	}, []spi.Manifest{storageManifest})
	if err != nil {
		t.Fatalf("minimal profile without controlconfig failed to resolve: %v", err)
	}
	if !slices.Contains(minRes.Order, "system.storage.router") || !slices.Contains(minRes.Order, "system.storage.readiness") {
		t.Fatalf("unexpected minimal order: %v", minRes.Order)
	}

	// 2. Full profile with controlconfig + datastore resolves acyclically in exact dependency order.
	var ctrlManifest, dsManifest spi.Manifest
	if err := manifestfile.Read(filepath.Join("..", "controlconfig", "extension.json"), &ctrlManifest); err != nil {
		t.Fatalf("read controlconfig extension.json: %v", err)
	}
	if err := manifestfile.Read(filepath.Join("..", "datastore", "extension.json"), &dsManifest); err != nil {
		t.Fatalf("read datastore extension.json: %v", err)
	}
	fullRes, err := assemble.Resolve(spi.Profile{
		Format: spi.Format,
		ID:     "storage-full",
		Selected: []string{
			"system.storage.router",
			"system.controlconfig.store",
			"system.storage.sync",
			"system.datastore.coordinator",
			"system.storage.manager",
			"system.storage.readiness",
		},
	}, []spi.Manifest{storageManifest, ctrlManifest, dsManifest})
	if err != nil {
		t.Fatalf("full profile failed to resolve acyclically: %v", err)
	}

	pos := func(id string) int { return slices.Index(fullRes.Order, id) }
	if !(pos("system.storage.router") < pos("system.controlconfig.store") &&
		pos("system.controlconfig.store") < pos("system.storage.sync") &&
		pos("system.storage.sync") < pos("system.datastore.coordinator") &&
		pos("system.datastore.coordinator") < pos("system.storage.manager")) {
		t.Fatalf("unexpected full topological order: %v", fullRes.Order)
	}
	if fullRes.Hosts["storage.probers@1"] != "system.storage.readiness" ||
		fullRes.Hosts["storage.slot-reporters@1"] != "system.storage.readiness" ||
		fullRes.Hosts["storage.probes@1"] != "system.storage.readiness" {
		t.Fatalf("unexpected slot hosts: %+v", fullRes.Hosts)
	}
}

func TestThinRegistrationForRouterSyncAndReadiness(t *testing.T) {
	settings, err := storageext.LoadTopology(t.Context(), configport.Values{
		"DATA_DIR": t.TempDir(),
	})
	if err != nil {
		t.Fatalf("LoadTopology: %v", err)
	}
	units := &stubUnitSink{}
	out, err := storageext.RegisterRouter(storageext.RouterInputs{
		Units:    units,
		Settings: settings,
	})
	if err != nil {
		t.Fatalf("RegisterRouter: %v", err)
	}
	if out.Router == nil || out.Mutator == nil {
		t.Fatal("RegisterRouter must provide Router and Mutator")
	}

	schemas := &stubSchemaSink{}
	if err := storageext.RegisterSync(storageext.SyncInputs{
		Units:    units,
		Topology: out.Router,
		Mutator:  out.Mutator,
		Reader:   stubReader{},
		Schemas:  schemas,
	}); err != nil {
		t.Fatalf("RegisterSync: %v", err)
	}
	if len(schemas.specs) != 3 || schemas.specs[0].Namespace != "system.topology" {
		t.Fatalf("expected system.topology + backup/migration schema contributions, got %+v", schemas.specs)
	}

	probes := storageext.NewProbes()
	if err := probes.AddProbe(storageport.ReadinessProbe{
		ID:      "ok",
		StoreID: "data_local",
		Kind:    storageport.KindRelational,
		Check:   func(context.Context) error { return nil },
	}); err != nil {
		t.Fatal(err)
	}
	readOut, err := storageext.RegisterReadiness(storageext.ReadinessInputs{Probes: probes})
	if err != nil || readOut.Check(t.Context()) != nil {
		t.Fatalf("RegisterReadiness failed: err=%v", err)
	}
}
