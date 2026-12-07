package store_test

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/schemas"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
	_ "modernc.org/sqlite"
)

type sampleCfg struct {
	Enabled   bool   `json:"enabled"`
	APIKey    string `json:"apiKey"`
	Pinned    string `json:"pinned"`
	PoolLimit int64  `json:"poolLimit"`
}

func newTestSchemas(t *testing.T) *schemas.Collection {
	t.Helper()
	col := schemas.NewCollection()
	if err := col.AddSchema(runtimecfg.SchemaSpec{
		Namespace: "integrations.sample",
		Owner:     "integrations.sample",
		Fields: []runtimecfg.FieldSpec{
			{Key: "enabled", Type: runtimecfg.TypeBool, Default: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			{Key: "apiKey", Type: runtimecfg.TypeString, Default: "", Sensitive: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			{Key: "pinned", Type: runtimecfg.TypeString, Default: "local-default", HotReload: true},
			{Key: "poolLimit", Type: runtimecfg.TypeInt, Default: int64(10), HotReload: false, ReloadMode: runtimecfg.ReloadRestartRequired},
		},
	}); err != nil {
		t.Fatal(err)
	}
	return col
}

func TestSQLiteControlStoreEncryptionLocalLockCASAndStatelessReplicaSync(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "control.db")
	ep := storageport.Endpoint{
		ID:       "control_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     dbPath,
	}
	policy := configport.NewLocalKeyPolicy([]string{"integrations.sample.pinned"})
	settings := store.Settings{MasterKey: "test-envelope-master-key", MasterKeyID: "v1"}

	// Start two independent stateless replica services sharing the same SQLite ConfigStore without a pubsub broker
	// to prove watermark catch-up works even under 100% push-broker packet loss.
	bA := store.NewSQLiteBackend(dbPath)
	bB := store.NewSQLiteBackend(dbPath)
	if err := bA.Open(t.Context()); err != nil {
		t.Fatalf("open backend A: %v", err)
	}
	defer func() { _ = bA.Close(t.Context()) }()
	if err := bB.Open(t.Context()); err != nil {
		t.Fatalf("open backend B: %v", err)
	}
	defer func() { _ = bB.Close(t.Context()) }()

	podA, err := store.NewService(store.Options{
		Endpoint: ep, Backend: bA, Schemas: newTestSchemas(t), LocalPolicy: policy, Settings: settings,
	})
	if err != nil {
		t.Fatal(err)
	}
	podB, err := store.NewService(store.Options{
		Endpoint: ep, Backend: bB, Schemas: newTestSchemas(t), LocalPolicy: policy, Settings: settings,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Pod B subscribes a lock-free typed Snapshot[sampleCfg].
	snapB := runtimecfg.NewSnapshot(podB, "integrations.sample", sampleCfg{Enabled: true, PoolLimit: 10})
	var watchCalls atomic.Int32
	unsub := snapB.Watch(func(_, next sampleCfg) {
		if next.APIKey == "sk-live-999" {
			watchCalls.Add(1)
		}
	})
	defer unsub()

	// 1. Local-key lock enforcement rejects writes to pinned field.
	_, err = podA.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"pinned": "console-hack",
	}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin-1"})
	if !errors.Is(err, runtimecfg.ErrFieldLockedLocal) {
		t.Fatalf("expected ErrFieldLockedLocal, got %v", err)
	}

	// 2. Write sensitive key via Pod A with CAS expectedVersion=0.
	v0 := int64(0)
	rec, err := podA.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled": true,
		"apiKey":  "sk-live-999",
	}, runtimecfg.PutNamespaceOptions{ExpectedVersion: &v0, ActorAccountID: "admin-1", ChangeNote: "initial"})
	if err != nil {
		t.Fatalf("PutNamespace failed: %v", err)
	}
	if rec.Version != 1 || rec.Values["apiKey"] != schemas.RedactedSentinel {
		t.Fatalf("expected version 1 and redacted response, got %+v", rec)
	}

	// Verify raw SQLite row on disk stores AES-256-GCM ciphertext and NEVER plaintext.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rawDB.Close()
	var persisted string
	if err := rawDB.QueryRow(`SELECT raw_json FROM control_config_namespaces WHERE namespace = 'integrations.sample'`).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(persisted, "sk-live-999") || !strings.Contains(persisted, "enc:v1:") {
		t.Fatalf("expected encrypted sensitive field on disk, got %s", persisted)
	}

	// 3. Stale CAS version must fail with ErrVersionConflict.
	_, err = podA.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled": false,
	}, runtimecfg.PutNamespaceOptions{ExpectedVersion: &v0, ActorAccountID: "admin-2"})
	if !errors.Is(err, runtimecfg.ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	// 4. Pod B syncs via monotonic change_seq watermark without any PubSub message.
	stB, err := podB.SyncNow(t.Context())
	if err != nil {
		t.Fatalf("Pod B SyncNow failed: %v", err)
	}
	if stB.AppliedSeq < 1 || stB.RestartRequired {
		t.Fatalf("unexpected Pod B status after hot reload: %+v", stB)
	}
	gotCfg := snapB.Get()
	if gotCfg.APIKey != "sk-live-999" || snapB.Version() != 1 || watchCalls.Load() != 1 {
		t.Fatalf("expected Pod B snapshot to decrypt & trigger Watch: cfg=%+v ver=%d watches=%d", gotCfg, snapB.Version(), watchCalls.Load())
	}

	// 5. Updating a ReloadRestartRequired field flips RestartRequired on Pod B after convergence.
	v1 := int64(1)
	_, err = podA.PutNamespace(t.Context(), "integrations.sample", map[string]any{
		"enabled":   true,
		"apiKey":    schemas.RedactedSentinel, // preserve existing encrypted secret!
		"poolLimit": int64(64),
	}, runtimecfg.PutNamespaceOptions{ExpectedVersion: &v1, ActorAccountID: "admin-1"})
	if err != nil {
		t.Fatalf("PutNamespace v2 failed: %v", err)
	}
	stB, err = podB.SyncNow(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !stB.RestartRequired {
		t.Fatalf("expected Pod B RestartRequired=true after restart_required field change, got %+v", stB)
	}
	if got := snapB.Get(); got.PoolLimit != 64 || got.APIKey != "sk-live-999" {
		t.Fatalf("expected preserved encrypted secret + updated poolLimit, got %+v", got)
	}

	// 6. Feature flag kill-switch written on Pod A converges on Pod B.
	if _, err := podA.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{
		Key: "video.hdr", Enabled: true, RolloutPercent: 100, ActorAccountID: "admin-1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := podB.SyncNow(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !runtimecfg.IsEnabled(t.Context(), podB, "video.hdr", runtimecfg.FlagSubject{UID: 42}, false) {
		t.Fatal("expected flag enabled on Pod B")
	}
	if _, err := podA.SetKillSwitch(t.Context(), "video.hdr", true, "admin-1", "incident"); err != nil {
		t.Fatal(err)
	}
	if _, err := podB.SyncNow(t.Context()); err != nil {
		t.Fatal(err)
	}
	res, err := podB.Evaluate(t.Context(), "video.hdr", runtimecfg.FlagSubject{UID: 42})
	if err != nil || res.Enabled || !res.KillSwitched {
		t.Fatalf("expected kill-switched result on Pod B, got %+v err=%v", res, err)
	}
}
