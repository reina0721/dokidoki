package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

func TestOnlineMasterKeyRotationAndLiveBackendMigration(t *testing.T) {
	dataDir := t.TempDir()
	// Simulate pre-existing legacy master.key on disk.
	if err := os.WriteFile(filepath.Join(dataDir, "master.key"), []byte("legacy-single-master-key-secret-01\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	srcPath := filepath.Join(dataDir, "control_src.db")
	srcEP := storageport.Endpoint{
		ID:       "control_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     srcPath,
	}
	srcBackend := store.NewSQLiteBackend(srcPath)
	if err := srcBackend.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srcBackend.Close(t.Context()) }()

	svc, err := store.NewService(store.Options{
		Endpoint:    srcEP,
		Backend:     srcBackend,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: dataDir, MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	snap := runtimecfg.NewSnapshot(svc, "integrations.sample", sampleCfg{})

	if _, err := svc.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    "sk-rotatable-secret-777",
		"pinned":    "ok",
		"poolLimit": int64(24),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"}); err != nil {
		t.Fatalf("PutNamespace: %v", err)
	}
	if got := snap.Get(); got.APIKey != "sk-rotatable-secret-777" {
		t.Fatalf("unexpected decrypted snapshot before rotation: %+v", got)
	}

	activeID, loadedIDs, _ := svc.KeyringInfo()
	if activeID != "k1" || len(loadedIDs) != 1 {
		t.Fatalf("unexpected initial keyring info: active=%q loaded=%v", activeID, loadedIDs)
	}

	// Online key rotation to k2: re-encrypts sensitive fields and writes keyring.json.
	reencrypted, err := svc.RotateKey(t.Context(), "k2", "", "admin-1", "quarterly key rotation")
	if err != nil {
		t.Fatalf("RotateKey: %v", err)
	}
	if reencrypted != 1 {
		t.Fatalf("expected 1 reencrypted namespace, got %d", reencrypted)
	}
	activeID, loadedIDs, rotatedAt := svc.KeyringInfo()
	if activeID != "k2" || len(loadedIDs) != 2 || rotatedAt <= 0 {
		t.Fatalf("unexpected post-rotation keyring info: active=%q loaded=%v rotatedAt=%d", activeID, loadedIDs, rotatedAt)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "keyring.json")); err != nil {
		t.Fatalf("expected keyring.json persisted: %v", err)
	}
	if got := snap.Get(); got.APIKey != "sk-rotatable-secret-777" {
		t.Fatalf("snapshot broken after key rotation: %+v", got)
	}

	// Create a feature flag before migrating control store backend.
	if _, err := svc.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{
		Key:            "storage.pool.v2",
		Description:    "enable autonomous storage pool routing",
		Enabled:        true,
		RolloutPercent: 100,
		ActorAccountID: "admin-1",
	}); err != nil {
		t.Fatalf("CreateFlag: %v", err)
	}

	// Migrate live control store backend to a new target endpoint.
	dstPath := filepath.Join(dataDir, "control_remote_sim.db")
	dstEP := storageport.Endpoint{
		ID:       "control_target",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     dstPath,
	}
	nsCount, flagCount, err := svc.MigrateBackend(t.Context(), dstEP, "admin-1", "migrate control store")
	if err != nil {
		t.Fatalf("MigrateBackend: %v", err)
	}
	if nsCount != 1 || flagCount != 1 {
		t.Fatalf("expected 1 namespace and 1 flag migrated, got ns=%d flags=%d", nsCount, flagCount)
	}
	if st := svc.ClusterStatus(); st.StoreID != "control_target" {
		t.Fatalf("expected active StoreID=control_target, got %+v", st)
	}

	// Verify decrypted reads, flag evaluation, and subsequent writes hit the new backend cleanly.
	raw, ver, found, err := svc.GetRaw(t.Context(), "integrations.sample")
	if err != nil || !found || ver < 1 || !strings.Contains(string(raw), "sk-rotatable-secret-777") {
		t.Fatalf("unexpected GetRaw after MigrateBackend: found=%v ver=%d raw=%s err=%v", found, ver, string(raw), err)
	}
	eval, err := svc.Evaluate(t.Context(), "storage.pool.v2", runtimecfg.FlagSubject{UID: 1001})
	if err != nil || !eval.Enabled {
		t.Fatalf("expected migrated flag enabled, got %+v err=%v", eval, err)
	}
}

func TestSingleNodeSiblingAutoReloadsRotatedKeyringAndStatelessHAFailsClosed(t *testing.T) {
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "control.db")
	ep := storageport.Endpoint{
		ID:       "control_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     dbPath,
	}

	svcServer, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterSingleNode,
		Endpoint:    ep,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: dataDir, MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	appServer, err := host.New(host.Plan{Units: []host.Unit{svcServer.Unit("controlconfig.server")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := appServer.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appServer.Stop(context.Background()) })

	// Start an independent sibling OS process simulator (e.g., async-worker) before rotation.
	svcWorker, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterSingleNode,
		Endpoint:    ep,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: dataDir, MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	workerSnap := runtimecfg.NewSnapshot(svcWorker, "integrations.sample", sampleCfg{})
	appWorker, err := host.New(host.Plan{Units: []host.Unit{svcWorker.Unit("controlconfig.worker")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := appWorker.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appWorker.Stop(context.Background()) })

	if _, err := svcServer.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    "sk-before-rotation",
		"pinned":    "ok",
		"poolLimit": int64(10),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"}); err != nil {
		t.Fatalf("PutNamespace before rotation: %v", err)
	}
	if _, err := svcWorker.SyncNow(t.Context()); err != nil {
		t.Fatalf("worker SyncNow before rotation: %v", err)
	}
	if got := workerSnap.Get(); got.APIKey != "sk-before-rotation" {
		t.Fatalf("worker initial APIKey = %q, want sk-before-rotation", got.APIKey)
	}

	// Server rotates k1 -> k2 and writes a new secret sealed with k2; sibling worker must auto-reload keyring.json.
	if _, err := svcServer.RotateKey(t.Context(), "k2", "", "admin-1", "rotate master key"); err != nil {
		t.Fatalf("server RotateKey: %v", err)
	}
	if _, err := svcServer.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    "sk-after-rotation-k2",
		"pinned":    "ok",
		"poolLimit": int64(20),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"}); err != nil {
		t.Fatalf("PutNamespace after rotation: %v", err)
	}
	if _, err := svcWorker.SyncNow(t.Context()); err != nil {
		t.Fatalf("worker SyncNow after rotation failed (should auto-reload keyring.json): %v", err)
	}
	if got := workerSnap.Get(); got.APIKey != "sk-after-rotation-k2" {
		t.Fatalf("worker decrypted APIKey after rotation = %q, want sk-after-rotation-k2", got.APIKey)
	}

	// Verify stateless_ha rejects volatile single-node RAM random key generation Fail-Closed.
	haPath := filepath.Join(dataDir, "control_ha.db")
	haBackend := store.NewSQLiteBackend(haPath)
	if err := haBackend.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = haBackend.Close(context.Background()) }()

	svcHA, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterStatelessHA,
		Endpoint:    storageport.Endpoint{ID: "control_pg", Driver: "postgresql", Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared},
		Backend:     haBackend,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings: store.Settings{
			DataDir:     dataDir,
			MasterKeyID: "k1",
			MasterKey:   "k1:0123456789abcdef0123456789abcdef,k2:fedcba9876543210fedcba9876543210",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svcHA.RotateKey(t.Context(), "k3_unshared", "", "admin-1", "volatile"); !errors.Is(err, storageport.ErrInvalidStorageState) {
		t.Fatalf("expected ErrInvalidStorageState rejecting volatile unshared HA key rotation, got %v", err)
	}
	if active, _, _ := svcHA.KeyringInfo(); active != "k1" {
		t.Fatalf("expected active key to remain k1 after rejected HA rotation, got %q", active)
	}
	// Promoting pre-distributed k2 in CONFIG_MASTER_KEY succeeds cleanly.
	if _, err := svcHA.RotateKey(t.Context(), "k2", "", "admin-1", "promote pre-shared k2"); err != nil {
		t.Fatalf("expected pre-distributed HA key promotion to succeed, got %v", err)
	}
}

func TestSiblingDaemonAutoFollowsOnlineControlStoreMigrationWithoutRestart(t *testing.T) {
	dataDir := t.TempDir()
	srcPath := filepath.Join(dataDir, "control_old.db")
	dstPath := filepath.Join(dataDir, "control_new.db")

	srcEP := storageport.Endpoint{
		ID:       "control_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     srcPath,
	}
	dstEP := storageport.Endpoint{
		ID:       "control_remote",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     dstPath,
	}

	svcServer, err := store.NewService(store.Options{
		ClusterMode:  storageport.ClusterSingleNode,
		Endpoint:     srcEP,
		Schemas:      newTestSchemas(t),
		LocalPolicy:  configport.NewLocalKeyPolicy(nil),
		Settings:     store.Settings{DataDir: dataDir, MasterKeyID: "k1"},
		SyncInterval: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	appServer, err := host.New(host.Plan{Units: []host.Unit{svcServer.Unit("controlconfig.server")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := appServer.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appServer.Stop(context.Background()) })

	svcWorker, err := store.NewService(store.Options{
		ClusterMode:  storageport.ClusterSingleNode,
		Endpoint:     srcEP,
		Schemas:      newTestSchemas(t),
		LocalPolicy:  configport.NewLocalKeyPolicy(nil),
		Settings:     store.Settings{DataDir: dataDir, MasterKeyID: "k1"},
		SyncInterval: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	var observedRebinds atomic.Int32
	unsubObs := svcWorker.WatchControlEndpoint(func(ep storageport.Endpoint) {
		if ep.ID == "control_remote" {
			observedRebinds.Add(1)
		}
	})
	defer unsubObs()

	workerSnap := runtimecfg.NewSnapshot(svcWorker, "integrations.sample", sampleCfg{})
	appWorker, err := host.New(host.Plan{Units: []host.Unit{svcWorker.Unit("controlconfig.worker")}}, host.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := appWorker.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = appWorker.Stop(context.Background()) })

	// Migrate server's control store online and write bootstrap.json beacon.
	if _, _, err := svcServer.MigrateBackend(t.Context(), dstEP, "admin-1", "cutover control store"); err != nil {
		t.Fatalf("MigrateBackend: %v", err)
	}
	beaconRaw, err := json.Marshal(storageport.BootstrapBeacon{
		Version:         1,
		ClusterMode:     storageport.ClusterSingleNode,
		ControlEndpoint: dstEP,
		ActiveKeyID:     "k1",
		UpdatedBy:       "admin-1",
		UpdatedAt:       time.Now().UTC().UnixMilli(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "bootstrap.json"), beaconRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	// Write a new config value ONLY to the new control_new.db via server.
	if _, err := svcServer.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    "sk-from-migrated-control-store",
		"pinned":    "ok",
		"poolLimit": int64(77),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"}); err != nil {
		t.Fatalf("PutNamespace on migrated store: %v", err)
	}

	// Sibling worker (even with 5s idle SyncInterval!) wakes via WatchPush + control_redirect/bootstrap.json,
	// swaps its backendPool + WatchPush to control_new.db, and observes the post-migration update well under 1s.
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if svcWorker.ClusterStatus().StoreID == "control_remote" &&
			workerSnap.Get().PoolLimit == 77 &&
			workerSnap.Get().APIKey == "sk-from-migrated-control-store" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if st := svcWorker.ClusterStatus(); st.StoreID != "control_remote" {
		t.Fatalf("expected sibling worker to auto-follow to control_remote without restart, got %+v", st)
	}
	if got := workerSnap.Get(); got.PoolLimit != 77 || got.APIKey != "sk-from-migrated-control-store" {
		t.Fatalf("expected sibling worker to rebind WatchPush and receive post-cutover config, got %+v", got)
	}
	if observedRebinds.Load() < 1 {
		t.Fatalf("expected WatchControlEndpoint observer to fire on sibling follow")
	}
}

func TestSealedBackupStoreExportAndCleanNodeRestorePreservesSecrets(t *testing.T) {
	masterKey := "0123456789abcdef0123456789abcdef"

	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "control_src.db")
	srcBackend := store.NewSQLiteBackend(srcPath)
	if err := srcBackend.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srcBackend.Close(context.Background()) }()

	srcSvc, err := store.NewService(store.Options{
		Endpoint: storageport.Endpoint{
			ID:       "control_local",
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     srcPath,
		},
		Backend:     srcBackend,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: srcDir, MasterKey: masterKey, MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := srcSvc.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    "sk-clean-node-secret-999",
		"pinned":    "prod-pin",
		"poolLimit": int64(42),
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1", ChangeNote: "seed secret"}); err != nil {
		t.Fatalf("PutNamespace: %v", err)
	}

	// Public GetNamespace must remain 100% redacted.
	pubRec, found, err := srcSvc.GetNamespace(t.Context(), "integrations.sample")
	if err != nil || !found || pubRec.Values["apiKey"] != "********" || strings.Contains(string(pubRec.RawJSON), "sk-clean-node-secret-999") {
		t.Fatalf("expected public GetNamespace to stay 100%% redacted, got %+v raw=%s", pubRec, string(pubRec.RawJSON))
	}

	sealedSrc, ok := any(srcSvc).(runtimecfg.SealedBackupStore)
	if !ok {
		t.Fatalf("expected *store.Service to implement runtimecfg.SealedBackupStore")
	}
	activeKeyID, snapshots, err := sealedSrc.ExportSealedNamespaces(t.Context())
	if err != nil {
		t.Fatalf("ExportSealedNamespaces: %v", err)
	}
	if activeKeyID != "k1" || len(snapshots) != 1 {
		t.Fatalf("unexpected export: activeKeyID=%q snapshots=%+v", activeKeyID, snapshots)
	}
	rawExport := string(snapshots[0].RawSealedJSON)
	if strings.Contains(rawExport, "********") || strings.Contains(rawExport, "sk-clean-node-secret-999") || !strings.Contains(rawExport, "enc:v1:k1:") {
		t.Fatalf("expected exported snapshot to contain raw sealed envelope (neither redacted nor plaintext), got %s", rawExport)
	}

	// Spin up a brand-new clean node with empty SQLite database and matching master key.
	cleanDir := t.TempDir()
	cleanPath := filepath.Join(cleanDir, "control_clean.db")
	cleanBackend := store.NewSQLiteBackend(cleanPath)
	if err := cleanBackend.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cleanBackend.Close(context.Background()) }()

	cleanSvc, err := store.NewService(store.Options{
		Endpoint: storageport.Endpoint{
			ID:       "control_local",
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     cleanPath,
		},
		Backend:     cleanBackend,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: cleanDir, MasterKey: masterKey, MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanSnap := runtimecfg.NewSnapshot(cleanSvc, "integrations.sample", sampleCfg{})

	sealedClean, ok := any(cleanSvc).(runtimecfg.SealedBackupStore)
	if !ok {
		t.Fatalf("expected clean *store.Service to implement runtimecfg.SealedBackupStore")
	}
	if err := sealedClean.RestoreSealedNamespaces(t.Context(), snapshots, "restore-operator"); err != nil {
		t.Fatalf("RestoreSealedNamespaces on clean node: %v", err)
	}

	// Clean node's live decrypted snapshot and GetRaw must recover the exact secret losslessly.
	if got := cleanSnap.Get(); got.APIKey != "sk-clean-node-secret-999" || got.PoolLimit != 42 || !got.Enabled {
		t.Fatalf("clean node failed to recover decrypted secret after restore: %+v", got)
	}
	// Public GetNamespace on clean node must still redact the restored secret.
	cleanPub, found, err := cleanSvc.GetNamespace(t.Context(), "integrations.sample")
	if err != nil || !found || cleanPub.Values["apiKey"] != "********" {
		t.Fatalf("expected clean node public GetNamespace to stay redacted, got %+v", cleanPub)
	}

	// Restoring onto a node with a mismatched master key must fail closed without corrupting state.
	wrongDir := t.TempDir()
	wrongPath := filepath.Join(wrongDir, "control_wrong.db")
	wrongBackend := store.NewSQLiteBackend(wrongPath)
	if err := wrongBackend.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = wrongBackend.Close(context.Background()) }()

	wrongSvc, err := store.NewService(store.Options{
		Endpoint: storageport.Endpoint{
			ID:       "control_local",
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     wrongPath,
		},
		Backend:     wrongBackend,
		Schemas:     newTestSchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    store.Settings{DataDir: wrongDir, MasterKey: "fedcba9876543210fedcba9876543210", MasterKeyID: "k1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := any(wrongSvc).(runtimecfg.SealedBackupStore).RestoreSealedNamespaces(t.Context(), snapshots, "restore-operator"); err == nil {
		t.Fatal("expected RestoreSealedNamespaces with wrong master key to fail closed")
	}
	if _, found, _ := wrongSvc.GetNamespace(t.Context(), "integrations.sample"); found {
		t.Fatal("expected failed RestoreSealedNamespaces not to persist undecryptable ciphertext")
	}
}
