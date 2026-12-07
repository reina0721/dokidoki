package topology_test

import (
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

func TestParseZeroDependencyDefaultIsolatesControlStoreToEmbeddedSQLite(t *testing.T) {
	settings, err := topology.Parse(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("expected zero-config default parse to succeed: %v", err)
	}
	ep, ok := settings.Topology.ResolveRole(storageport.RoleConfig)
	if !ok {
		t.Fatal("expected storage.config role to be bound by default")
	}
	if ep.Driver != "sqlite" || ep.Kind != storageport.KindRelational || ep.Locality != storageport.LocalityEmbeddedLocal {
		t.Fatalf("unexpected default control store endpoint: %+v", ep)
	}
	if !settings.LocalPolicy.IsLocked("storage", "config") || !settings.LocalPolicy.IsLocked("store", "control_local") {
		t.Fatal("expected default local-keys lock on store.* and storage.*")
	}
}

func TestParseRejectsEmbeddedControlStoreInStatelessClusterMode(t *testing.T) {
	_, err := topology.Parse(t.Context(), configport.Values{
		"CLUSTER_MODE": "stateless_ha",
	})
	if err == nil {
		t.Fatal("expected stateless_ha with default embedded sqlite control store to fail closed")
	}
}

func TestParseClusterModeWithSharedPostgresControlStoreAndSplitBusinessStores(t *testing.T) {
	raw := `{
		"clusterMode": "stateless_ha",
		"stores": {
			"ctrl_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/ctrl"},
			"identity_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/identity"},
			"video_doc": {"type": "mongodb", "uri": "mongodb://m:27017", "database": "video_db"},
			"jobs_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/jobs"}
		},
		"bindings": {
			"config": "ctrl_pg",
			"jobs": "jobs_pg",
			"default": "video_doc",
			"groups": {"identity": "identity_pg"}
		}
	}`
	settings, err := topology.Parse(t.Context(), configport.Values{
		"STORAGE_TOPOLOGY_JSON": raw,
		"CONFIG_LOCAL_KEYS":     "security.headers.hsts,domains.feed.*",
	})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	router := topology.NewRouter(settings.Topology)
	ctrl, ok := router.ResolveRole(storageport.RoleConfig)
	if !ok || ctrl.Driver != "postgresql" || ctrl.Locality != storageport.LocalityNetworkShared {
		t.Fatalf("unexpected control store: %+v", ctrl)
	}
	idEP, err := router.ResolveExtension("domains.accounts", "identity", storageport.KindRelational)
	if err != nil || idEP.ID != "identity_pg" {
		t.Fatalf("expected identity_pg, got %+v err=%v", idEP, err)
	}
	vidEP, err := router.ResolveExtension("domains.videos", "video", storageport.KindDocument)
	if err != nil || vidEP.ID != "video_doc" {
		t.Fatalf("expected video_doc, got %+v err=%v", vidEP, err)
	}
	if !settings.LocalPolicy.IsLocked("security.headers", "hsts") || !settings.LocalPolicy.IsLocked("domains.feed", "maxItems") {
		t.Fatal("expected custom local-keys policy matches")
	}
	if settings.LocalPolicy.IsLocked("security.headers", "frameOptions") {
		t.Fatal("unexpected lock on unpinned field")
	}
}
