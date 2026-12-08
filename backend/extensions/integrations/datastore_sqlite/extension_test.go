package datastoresqlite_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	datastoresqlite "github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_sqlite"
)

type fakeDriverSink struct {
	plugins []datastore.DriverPlugin
}

func (s *fakeDriverSink) AddDriver(p datastore.DriverPlugin) error {
	s.plugins = append(s.plugins, p)
	return nil
}

type fakeProberSink struct {
	probers []storage.EndpointProber
}

func (s *fakeProberSink) AddProber(p storage.EndpointProber) error {
	s.probers = append(s.probers, p)
	return nil
}

func TestRegisterContributesDriverAndProber(t *testing.T) {
	drivers := &fakeDriverSink{}
	probers := &fakeProberSink{}

	if err := datastoresqlite.Register(datastoresqlite.Inputs{
		Drivers: drivers,
		Probers: probers,
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if len(drivers.plugins) != 1 {
		t.Fatalf("expected 1 driver plugin, got %d", len(drivers.plugins))
	}
	dp := drivers.plugins[0]
	if dp.ID != "sqlite" {
		t.Fatalf("driver ID = %q, want sqlite", dp.ID)
	}
	if !slices.Equal(dp.Drivers, []string{"sqlite", "sqlite3"}) {
		t.Fatalf("driver aliases = %v, want [sqlite sqlite3]", dp.Drivers)
	}
	if dp.Open == nil || dp.Probe == nil {
		t.Fatal("driver Open and Probe must be non-nil")
	}

	if len(probers.probers) != 1 {
		t.Fatalf("expected 1 prober, got %d", len(probers.probers))
	}
	ep := probers.probers[0]
	if ep.ID != "sqlite" || !slices.Equal(ep.Drivers, []string{"sqlite", "sqlite3"}) || ep.Probe == nil {
		t.Fatalf("unexpected prober: %+v", ep)
	}

	// Verify Open and Probe work end-to-end through the registered plugin functions.
	dbPath := filepath.Join(t.TempDir(), "nested", "ext.db")
	endpoint := storage.Endpoint{
		ID:       "sqlite-local",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     dbPath,
	}
	probe := ep.Probe(t.Context(), endpoint)
	if !probe.Reachable || probe.Error != "" {
		t.Fatalf("Probe failed: %+v", probe)
	}

	backend, err := dp.Open(t.Context(), endpoint)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := backend.Close(t.Context()); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()
	if err := backend.Ping(t.Context()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestRegisterRejectsNilSinks(t *testing.T) {
	if err := datastoresqlite.Register(datastoresqlite.Inputs{
		Probers: &fakeProberSink{},
	}); err == nil {
		t.Fatal("expected error when Drivers sink is nil")
	}
	if err := datastoresqlite.Register(datastoresqlite.Inputs{
		Drivers: &fakeDriverSink{},
	}); err == nil {
		t.Fatal("expected error when Probers sink is nil")
	}
}

func TestManifestFormat2BindingsValid(t *testing.T) {
	raw, err := os.ReadFile("extension.json")
	if err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	var m spi.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal extension.json: %v", err)
	}
	if m.Format != spi.NamedFormat {
		t.Fatalf("manifest format = %d, want %d", m.Format, spi.NamedFormat)
	}
	if m.ID != "integrations.datastore-sqlite" {
		t.Fatalf("manifest id = %q", m.ID)
	}
	if len(m.Units) != 1 || m.Units[0].ID != "integrations.datastore-sqlite.driver" {
		t.Fatalf("unexpected units: %+v", m.Units)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings: %v", err)
	}
}
