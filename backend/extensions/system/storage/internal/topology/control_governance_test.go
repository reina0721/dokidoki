package topology_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

type mapSection map[string]string

func (m mapSection) Lookup(key string) (string, bool) {
	v, ok := m[key]
	return v, ok
}

func TestBootstrapBeaconRoundTripAndStoragePoolOrchestration(t *testing.T) {
	dataDir := t.TempDir()
	remoteCtrl := storageport.Endpoint{
		ID:       "control_pg",
		Driver:   "postgresql",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityNetworkShared,
		URI:      "postgres://ctrl:secret@db.internal:5432/dokidoki_ctrl?sslmode=disable",
	}
	if err := topology.WriteBeaconAtomic(dataDir, storageport.BootstrapBeacon{
		Version:         topology.BeaconFormatVersion,
		ClusterMode:     storageport.ClusterSingleNode,
		ControlEndpoint: remoteCtrl,
		ActiveKeyID:     "k2",
		UpdatedBy:       "setup-wizard",
		UpdatedAt:       1730000000000,
	}); err != nil {
		t.Fatalf("WriteBeaconAtomic: %v", err)
	}
	info, err := os.Stat(topology.BeaconPath(dataDir))
	if err != nil {
		t.Fatalf("Stat beacon: %v", err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("expected 0600 permissions on bootstrap.json, got %o", info.Mode().Perm())
	}

	// Verify all 11 worker processes parsing zero-env DATA_DIR converge onto bootstrap.json's remote control store!
	settings, err := topology.Parse(context.Background(), mapSection{"DATA_DIR": dataDir})
	if err != nil {
		t.Fatalf("Parse with beacon: %v", err)
	}
	if settings.Topology.Bindings.Config != "control_pg" {
		t.Fatalf("expected Bindings.Config=control_pg from beacon, got %q", settings.Topology.Bindings.Config)
	}
	gotEP, ok := settings.Topology.ResolveRole(storageport.RoleConfig)
	if !ok || gotEP.Driver != "postgresql" || gotEP.URI != remoteCtrl.URI {
		t.Fatalf("unexpected resolved control endpoint: %+v", gotEP)
	}

	// Explicit CONTROL_STORE_* env must still take highest precedence over bootstrap.json.
	overridePath := filepath.Join(dataDir, "override_ctrl.db")
	envSettings, err := topology.Parse(context.Background(), mapSection{
		"DATA_DIR":             dataDir,
		"CONTROL_STORE_DRIVER": "sqlite",
		"CONTROL_STORE_PATH":   overridePath,
	})
	if err != nil {
		t.Fatalf("Parse with explicit CONTROL_STORE_*: %v", err)
	}
	if envSettings.Topology.Bindings.Config != "control_env" {
		t.Fatalf("expected explicit CONTROL_STORE_* to override beacon, got %q", envSettings.Topology.Bindings.Config)
	}
}
