package topology_test

import (
	"path/filepath"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

func TestParseZeroConfigSingleNodeSynthesizesIsolatedDefaultTopology(t *testing.T) {
	customDir := filepath.Join(t.TempDir(), "state")
	settings, err := topology.Parse(t.Context(), configport.Values{
		"DATA_DIR": customDir,
	})
	if err != nil {
		t.Fatalf("expected zero-config default parse to succeed: %v", err)
	}
	if settings.DataDir != customDir {
		t.Fatalf("DataDir = %q, want %q", settings.DataDir, customDir)
	}
	if settings.Topology.ClusterMode != storageport.ClusterSingleNode {
		t.Fatalf("ClusterMode = %q, want %q", settings.Topology.ClusterMode, storageport.ClusterSingleNode)
	}

	type wantSlot struct {
		role     string
		id       string
		driver   string
		kind     storageport.EngineKind
		locality storageport.Locality
		path     string
	}
	wants := []wantSlot{
		{storageport.RoleConfig, "control_local", "sqlite", storageport.KindRelational, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "control.db")},
		{storageport.RoleDefault, "data_local", "sqlite", storageport.KindRelational, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "data.db")},
		{storageport.RoleJobs, "jobs_local", "sqlite", storageport.KindRelational, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "jobs.db")},
		{storageport.RoleAudit, "audit_local", "sqlite", storageport.KindRelational, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "audit.db")},
		{storageport.RoleBlob, "blob_local", "local", storageport.KindBlob, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "blobs")},
		{storageport.RoleCache, "cache_local", "memory", storageport.KindEphemeral, storageport.LocalityEmbeddedLocal, ""},
		{storageport.RolePubSub, "pubsub_local", "memory", storageport.KindEphemeral, storageport.LocalityEmbeddedLocal, ""},
		{storageport.RoleSearch, "search_local", "embedded", storageport.KindSearch, storageport.LocalityEmbeddedLocal, filepath.Join(customDir, "search")},
	}
	for _, w := range wants {
		ep, ok := settings.Topology.ResolveRole(w.role)
		if !ok {
			t.Fatalf("role %q was not bound by default", w.role)
		}
		if ep.ID != w.id || ep.Driver != w.driver || ep.Kind != w.kind || ep.Locality != w.locality || ep.Path != w.path {
			t.Errorf("role %q resolved to %+v, want id=%s driver=%s kind=%s locality=%s path=%s",
				w.role, ep, w.id, w.driver, w.kind, w.locality, w.path)
		}
	}

	// Default Tier-0 bootstrap locks protect bootstrap.* while leaving dynamic topology unlocked.
	if !settings.LocalPolicy.IsLocked("bootstrap", "config_store.uri") ||
		!settings.LocalPolicy.IsLocked("bootstrap", "master_key") ||
		!settings.LocalPolicy.IsLocked("bootstrap", "cluster_mode") {
		t.Fatal("expected default Tier-0 local-keys lock on bootstrap.*")
	}
	if settings.LocalPolicy.IsLocked("system.topology", "stores_json") {
		t.Fatal("expected system.topology.stores_json to remain editable by console")
	}
}

func TestParseLegacyDatabaseURIBridgeStillDefaultsAuxiliarySlots(t *testing.T) {
	settings, err := topology.Parse(t.Context(), configport.Values{
		"DATA_DIR":       "/tmp/doki-legacy",
		"DATABASE_URI":   "mongodb://user:pass@mongo:27017",
		"DATABASE_NAME":  "dokidoki",
		"AUDIT_DATABASE": "dokidoki_audit",
	})
	if err != nil {
		t.Fatalf("legacy bridge parse failed: %v", err)
	}
	defEP, ok := settings.Topology.ResolveRole(storageport.RoleDefault)
	if !ok || defEP.ID != "default_doc" || defEP.Driver != "mongodb" || defEP.Kind != storageport.KindDocument || defEP.Database != "dokidoki" {
		t.Fatalf("unexpected default endpoint: %+v ok=%v", defEP, ok)
	}
	auditEP, ok := settings.Topology.ResolveRole(storageport.RoleAudit)
	if !ok || auditEP.ID != "audit_doc" || auditEP.Database != "dokidoki_audit" {
		t.Fatalf("unexpected legacy audit endpoint: %+v ok=%v", auditEP, ok)
	}
	// Auxiliary single-node roles still default cleanly.
	for _, pair := range [][2]string{
		{storageport.RoleConfig, "control_local"},
		{storageport.RoleJobs, "jobs_local"},
		{storageport.RoleBlob, "blob_local"},
		{storageport.RoleCache, "cache_local"},
		{storageport.RolePubSub, "pubsub_local"},
		{storageport.RoleSearch, "search_local"},
	} {
		ep, ok := settings.Topology.ResolveRole(pair[0])
		if !ok || ep.ID != pair[1] {
			t.Fatalf("role %q = %+v (ok=%v), want store %q", pair[0], ep, ok, pair[1])
		}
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

func TestParseClusterModeWithSharedStoresAndSearchDrivers(t *testing.T) {
	raw := `{
		"clusterMode": "stateless_ha",
		"stores": {
			"ctrl_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/ctrl"},
			"identity_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/identity"},
			"video_doc": {"type": "mongodb", "uri": "mongodb://m:27017", "database": "video_db"},
			"jobs_pg": {"type": "postgresql", "uri": "postgresql://u:p@pg:5432/jobs"},
			"search_meili": {"driver": "meilisearch", "uri": "http://meili:7700"},
			"blob_s3": {"driver": "r2", "uri": "https://r2.example.com"}
		},
		"bindings": {
			"config": "ctrl_pg",
			"jobs": "jobs_pg",
			"blob": "blob_s3",
			"search": "search_meili",
			"default": "video_doc",
			"groups": {"identity": "identity_pg"},
			"domainBlobs": {"domains.videos": "blob_s3"},
			"domainSearch": {"domains.search": "search_meili"}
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
	searchEP, ok := router.ResolveRole(storageport.RoleSearch)
	if !ok || searchEP.Driver != "meilisearch" || searchEP.Kind != storageport.KindSearch || searchEP.Locality != storageport.LocalityNetworkShared {
		t.Fatalf("unexpected search store: %+v", searchEP)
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

func TestClassifyDriverSearchAndAllEngines(t *testing.T) {
	cases := []struct {
		raw      string
		kind     storageport.EngineKind
		locality storageport.Locality
		driver   string
		ok       bool
	}{
		{"sqlite", storageport.KindRelational, storageport.LocalityEmbeddedLocal, "sqlite", true},
		{"sqlite3", storageport.KindRelational, storageport.LocalityEmbeddedLocal, "sqlite", true},
		{"pg", storageport.KindRelational, storageport.LocalityNetworkShared, "postgresql", true},
		{"mongodb", storageport.KindDocument, storageport.LocalityNetworkShared, "mongodb", true},
		{"local", storageport.KindBlob, storageport.LocalityEmbeddedLocal, "local", true},
		{"minio", storageport.KindBlob, storageport.LocalityNetworkShared, "s3", true},
		{"memory", storageport.KindEphemeral, storageport.LocalityEmbeddedLocal, "memory", true},
		{"valkey", storageport.KindEphemeral, storageport.LocalityNetworkShared, "redis", true},
		{"nats", storageport.KindEphemeral, storageport.LocalityNetworkShared, "nats", true},
		{"embedded", storageport.KindSearch, storageport.LocalityEmbeddedLocal, "embedded", true},
		{"meilisearch", storageport.KindSearch, storageport.LocalityNetworkShared, "meilisearch", true},
		{"elasticsearch", storageport.KindSearch, storageport.LocalityNetworkShared, "elasticsearch", true},
		{"opensearch", storageport.KindSearch, storageport.LocalityNetworkShared, "opensearch", true},
		{"unknown_engine", "", "", "", false},
	}
	for _, tc := range cases {
		k, l, d, ok := topology.ClassifyDriver(tc.raw)
		if ok != tc.ok || k != tc.kind || l != tc.locality || d != tc.driver {
			t.Errorf("ClassifyDriver(%q) = (%s, %s, %s, %v), want (%s, %s, %s, %v)",
				tc.raw, k, l, d, ok, tc.kind, tc.locality, tc.driver, tc.ok)
		}
	}
}
