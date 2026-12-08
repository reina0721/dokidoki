package topology_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

type fakeMigrator struct {
	nonEmpty map[string]bool
	history  map[string]storageport.MigrationStatus
	lastReq  storageport.MigrationRequest
	lastSrc  string
	execErr  error
}

func (m *fakeMigrator) HasPersistedData(_ context.Context, scopeKind, target string) (bool, error) {
	return m.nonEmpty[scopeKind+":"+target], nil
}

func (m *fakeMigrator) ExecuteMigration(
	ctx context.Context,
	req storageport.MigrationRequest,
	sourceStoreID, actor string,
	onCutover func(ctx context.Context) error,
) (storageport.MigrationStatus, error) {
	m.lastReq = req
	m.lastSrc = sourceStoreID
	if m.execErr != nil {
		return storageport.MigrationStatus{State: "failed", Error: m.execErr.Error()}, m.execErr
	}
	if !req.CopyOnly && onCutover != nil {
		if err := onCutover(ctx); err != nil {
			return storageport.MigrationStatus{State: "failed", Error: err.Error()}, err
		}
	}
	st := storageport.MigrationStatus{
		ID:             "mig-1",
		ScopeKind:      req.ScopeKind,
		Target:         req.Target,
		SourceStoreID:  sourceStoreID,
		TargetStoreID:  req.TargetStoreID,
		CopyOnly:       req.CopyOnly,
		State:          "completed",
		ActorAccountID: actor,
	}
	if m.history == nil {
		m.history = map[string]storageport.MigrationStatus{}
	}
	m.history[st.ID] = st
	return st, nil
}

func (m *fakeMigrator) GetMigration(_ context.Context, id string) (storageport.MigrationStatus, bool, error) {
	st, ok := m.history[id]
	return st, ok, nil
}

func (m *fakeMigrator) ListMigrations(_ context.Context, limit int) ([]storageport.MigrationStatus, error) {
	var out []storageport.MigrationStatus
	for _, st := range m.history {
		out = append(out, st)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func TestManagerUpsertPreservesSecretsProtectsBootstrapAndDeletesSafely(t *testing.T) {
	router := topology.NewDynamicRouter(baseSingleNodeTopology())
	admin := newFakeControlAdmin()
	probers := topology.NewProberCollection()
	reporters := topology.NewSlotReporterCollection()

	var probedEP storageport.Endpoint
	if err := probers.AddProber(storageport.EndpointProber{
		ID:      "postgresql",
		Drivers: []string{"postgresql", "postgres", "pg"},
		Probe: func(_ context.Context, ep storageport.Endpoint) storageport.ProbeResult {
			probedEP = ep
			return storageport.ProbeResult{StoreID: ep.ID, Driver: ep.Driver, Kind: ep.Kind, Reachable: true, LatencyMs: 4}
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := reporters.AddSlotReporter(storageport.SlotStatusReporter{
		ID: "datastore",
		Report: func() []storageport.SlotStatus {
			return []storageport.SlotStatus{
				{Slot: "default", Scope: "domains.videos", StoreID: "data_local", Driver: "sqlite", ActiveGeneration: 1},
			}
		},
	}); err != nil {
		t.Fatal(err)
	}

	mgr, err := topology.NewManager(topology.ManagerOptions{
		Router:        router,
		Mutator:       router,
		Admin:         admin,
		Probers:       probers,
		SlotReporters: reporters,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// RedactedView merges live SlotStatuses.
	view := mgr.RedactedView()
	if len(view.Slots) != 1 || view.Slots[0].Scope != "domains.videos" {
		t.Fatalf("expected merged SlotStatuses in RedactedView, got %+v", view.Slots)
	}

	// Upsert forbids modifying Tier-0 config store.
	if _, err := mgr.UpsertEndpoint(t.Context(), storageport.Endpoint{
		ID:     "control_local",
		Driver: "sqlite",
		Path:   "/tmp/hack.db",
	}, nil, "admin-1", "attempt"); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock modifying Tier-0 config store, got %v", err)
	}

	// Upsert adds a new PostgreSQL store with secrets and optimistic version lock v0.
	v0 := int64(0)
	view, err = mgr.UpsertEndpoint(t.Context(), storageport.Endpoint{
		ID:          "pg_main",
		Driver:      "pg", // alias should normalize to postgresql
		URI:         "postgresql://pg:5432/app",
		Password:    "top-secret-pw",
		TLSKey:      "private-tls-key",
		MaxPoolSize: 16,
		Options: map[string]string{
			"apiToken": "tok-123",
			"sslmode":  "require",
		},
	}, &v0, "admin-1", "add pg")
	if err != nil {
		t.Fatalf("UpsertEndpoint add pg_main failed: %v", err)
	}
	if view.Version != 1 {
		t.Fatalf("expected version 1, got %d", view.Version)
	}

	// Stale expectedVersion fails with ErrVersionConflict.
	if _, err := mgr.UpsertEndpoint(t.Context(), storageport.Endpoint{
		ID:     "pg_main",
		Driver: "postgresql",
		URI:    "postgresql://pg:5432/app",
	}, &v0, "admin-2", "stale"); !errors.Is(err, runtimecfg.ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// Update existing store passing "" and "********" preserves existing Password, TLSKey, and sensitive Options.
	v1 := int64(1)
	_, err = mgr.UpsertEndpoint(t.Context(), storageport.Endpoint{
		ID:          "pg_main",
		Driver:      "postgresql",
		URI:         "postgresql://pg:5432/app",
		Password:    "********",
		TLSKey:      "",
		MaxPoolSize: 64,
		Options: map[string]string{
			"apiToken": "********",
			"sslmode":  "verify-full",
		},
	}, &v1, "admin-1", "tune pool")
	if err != nil {
		t.Fatalf("UpsertEndpoint update pg_main failed: %v", err)
	}
	saved := router.Snapshot().Stores["pg_main"]
	if saved.Driver != "postgresql" || saved.Password != "top-secret-pw" || saved.TLSKey != "private-tls-key" ||
		saved.Options["apiToken"] != "tok-123" || saved.Options["sslmode"] != "verify-full" || saved.MaxPoolSize != 64 {
		t.Fatalf("expected preserved secrets and updated pool size, got %+v", saved)
	}

	// ProbeEndpoint dispatches by driver alias and preserves saved secret on existing store probe.
	probeRes := mgr.ProbeEndpoint(t.Context(), storageport.Endpoint{
		ID:       "pg_main",
		Driver:   "pg",
		URI:      "postgresql://pg:5432/app",
		Password: "********",
	})
	if !probeRes.Reachable || probedEP.Password != "top-secret-pw" || probedEP.Driver != "postgresql" {
		t.Fatalf("unexpected probe result=%+v ep=%+v", probeRes, probedEP)
	}

	// ProbeEndpoint returns clear error when no prober registered.
	missingRes := mgr.ProbeEndpoint(t.Context(), storageport.Endpoint{Driver: "meilisearch"})
	if missingRes.Reachable || !strings.Contains(missingRes.Error, "meilisearch") {
		t.Fatalf("expected clear error for unregistered driver prober, got %+v", missingRes)
	}

	// DeleteEndpoint rejects Tier-0 config store and referenced stores.
	if _, err := mgr.DeleteEndpoint(t.Context(), "control_local", nil, "admin-1", ""); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock deleting control_local, got %v", err)
	}
	if _, err := mgr.DeleteEndpoint(t.Context(), "data_local", nil, "admin-1", ""); !errors.Is(err, storageport.ErrStoreInUse) {
		t.Fatalf("expected ErrStoreInUse deleting active default store, got %v", err)
	}

	// Deleting unused pg_main succeeds.
	v2 := int64(2)
	view, err = mgr.DeleteEndpoint(t.Context(), "pg_main", &v2, "admin-1", "cleanup")
	if err != nil {
		t.Fatalf("DeleteEndpoint pg_main failed: %v", err)
	}
	if _, exists := router.Snapshot().Stores["pg_main"]; exists || view.Version != 3 {
		t.Fatalf("expected pg_main deleted at version 3, view=%+v", view)
	}
}

func TestManagerUpdateBindingsMigrationGuardAndStatelessHA(t *testing.T) {
	initial := baseSingleNodeTopology()
	initial.Stores["pg_target"] = storageport.Endpoint{
		ID:       "pg_target",
		Driver:   "postgresql",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityNetworkShared,
		URI:      "postgresql://pg:5432/target",
	}
	initial.Stores["blob_s3"] = storageport.Endpoint{
		ID:       "blob_s3",
		Driver:   "s3",
		Kind:     storageport.KindBlob,
		Locality: storageport.LocalityNetworkShared,
		URI:      "https://s3.example.com",
	}
	router := topology.NewDynamicRouter(initial)
	admin := newFakeControlAdmin()
	migrator := &fakeMigrator{
		nonEmpty: map[string]bool{
			"role:default": true,
		},
	}

	mgr, err := topology.NewManager(topology.ManagerOptions{
		Router:   router,
		Mutator:  router,
		Admin:    admin,
		Migrator: migrator,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Trying to change non-empty default DataStore binding without forceNonEmpty returns ErrMigrationRequired.
	_, err = mgr.UpdateBindings(t.Context(), storageport.Bindings{
		Default: "pg_target", // Config intentionally omitted -> preserved as control_local
	}, false, nil, "admin-1", "switch default")
	if !errors.Is(err, storageport.ErrMigrationRequired) {
		t.Fatalf("expected ErrMigrationRequired for non-empty default store, got %v", err)
	}

	// Updating non-DataStore binding (Blob) succeeds without triggering DataStore migration guard,
	// and preserves Tier-0 bindings.Config when omitted.
	view, err := mgr.UpdateBindings(t.Context(), storageport.Bindings{
		Default: "data_local",
		Blob:    "blob_s3",
	}, false, nil, "admin-1", "bind s3")
	if err != nil {
		t.Fatalf("UpdateBindings blob failed: %v", err)
	}
	if view.Bindings.Config != "control_local" || view.Bindings.Blob != "blob_s3" {
		t.Fatalf("unexpected bindings after blob update: %+v", view.Bindings)
	}

	// Explicit attempt to replace Tier-0 bindings.Config fails with ErrBootstrapStoreLock.
	_, err = mgr.UpdateBindings(t.Context(), storageport.Bindings{
		Config:  "pg_target",
		Default: "data_local",
	}, true, nil, "admin-1", "hijack config")
	if !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock when changing bindings.Config, got %v", err)
	}

	// Incompatible engine kind (binding blob store to default DataStore) fails with ErrEngineIncompatible.
	_, err = mgr.UpdateBindings(t.Context(), storageport.Bindings{
		Default: "blob_s3",
	}, true, nil, "admin-1", "bad kind")
	if !errors.Is(err, storageport.ErrEngineIncompatible) {
		t.Fatalf("expected ErrEngineIncompatible, got %v", err)
	}

	// With forceNonEmpty=true, changing default binding succeeds.
	view, err = mgr.UpdateBindings(t.Context(), storageport.Bindings{
		Default: "pg_target",
		Blob:    "blob_s3",
	}, true, nil, "admin-1", "force switch")
	if err != nil {
		t.Fatalf("UpdateBindings forceNonEmpty failed: %v", err)
	}
	if view.Bindings.Default != "pg_target" || view.Bindings.Config != "control_local" {
		t.Fatalf("unexpected bindings after forced switch: %+v", view.Bindings)
	}

	// stateless_ha cluster mode rejects binding any embedded_local store.
	haTop := storageport.Topology{
		ClusterMode: storageport.ClusterStatelessHA,
		Stores: map[string]storageport.Endpoint{
			"ctrl_pg": {
				ID: "ctrl_pg", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/ctrl",
			},
			"app_pg": {
				ID: "app_pg", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, URI: "postgresql://pg:5432/app",
			},
			"local_disk": {
				ID: "local_disk", Driver: "local", Kind: storageport.KindBlob, Locality: storageport.LocalityEmbeddedLocal, Path: "./data/blobs",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "ctrl_pg",
			Default: "app_pg",
		},
	}
	haRouter := topology.NewDynamicRouter(haTop)
	haMgr, err := topology.NewManager(topology.ManagerOptions{
		Router:  haRouter,
		Mutator: haRouter,
		Admin:   newFakeControlAdmin(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = haMgr.UpdateBindings(t.Context(), storageport.Bindings{
		Default: "app_pg",
		Blob:    "local_disk",
	}, true, nil, "admin-1", "split brain")
	if !errors.Is(err, storageport.ErrClusterLocalStore) {
		t.Fatalf("expected ErrClusterLocalStore in stateless_ha mode, got %v", err)
	}
}

func TestManagerStartMigrationAtomicallyCutsOverBindings(t *testing.T) {
	initial := baseSingleNodeTopology()
	initial.Stores["pg_target"] = storageport.Endpoint{
		ID:       "pg_target",
		Driver:   "postgresql",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityNetworkShared,
		URI:      "postgresql://pg:5432/target",
	}
	router := topology.NewDynamicRouter(initial)
	admin := newFakeControlAdmin()
	migrator := &fakeMigrator{}

	mgr, err := topology.NewManager(topology.ManagerOptions{
		Router:   router,
		Mutator:  router,
		Admin:    admin,
		Migrator: migrator,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Forbid migrating Tier-0 config role.
	if _, err := mgr.StartMigration(t.Context(), storageport.MigrationRequest{
		ScopeKind:     "role",
		Target:        storageport.RoleConfig,
		TargetStoreID: "pg_target",
	}, "admin-1"); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock for role:config migration, got %v", err)
	}

	// Execute live migration for role:default -> pg_target and verify atomic cutover.
	status, err := mgr.StartMigration(t.Context(), storageport.MigrationRequest{
		ScopeKind:     "role",
		Target:        storageport.RoleDefault,
		TargetStoreID: "pg_target",
	}, "admin-1")
	if err != nil {
		t.Fatalf("StartMigration failed: %v", err)
	}
	if status.State != "completed" || status.SourceStoreID != "data_local" || status.TargetStoreID != "pg_target" {
		t.Fatalf("unexpected migration status: %+v", status)
	}
	if ep, ok := router.ResolveRole(storageport.RoleDefault); !ok || ep.ID != "pg_target" {
		t.Fatalf("expected default role cut over to pg_target, got %+v ok=%v", ep, ok)
	}

	got, found, err := mgr.GetMigration(t.Context(), "mig-1")
	if err != nil || !found || got.ID != "mig-1" {
		t.Fatalf("GetMigration failed: got=%+v found=%v err=%v", got, found, err)
	}
	list, err := mgr.ListMigrations(t.Context(), 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListMigrations failed: len=%d err=%v", len(list), err)
	}
}
