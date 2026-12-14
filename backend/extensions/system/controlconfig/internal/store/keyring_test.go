package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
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
