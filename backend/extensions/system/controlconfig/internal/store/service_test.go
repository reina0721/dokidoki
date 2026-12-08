package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	ctrlcrypto "github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/crypto"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/schemas"
	"github.com/reina0721/dokidoki/backend/extensions/system/controlconfig/internal/store"
	"github.com/reina0721/dokidoki/backend/kernel/host"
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

func newTopologySchemas(t *testing.T) *schemas.Collection {
	t.Helper()
	col := schemas.NewCollection()
	if err := col.AddSchema(runtimecfg.SchemaSpec{
		Namespace: "system.topology",
		Owner:     "system.storage",
		Fields: []runtimecfg.FieldSpec{
			{Key: "stores_json", Type: runtimecfg.TypeString, Default: "{}", Sensitive: true, HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			{Key: "bindings_json", Type: runtimecfg.TypeString, Default: "{}", HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			{Key: "cluster_mode", Type: runtimecfg.TypeString, Default: "single_node", LockedLocal: true, ReloadMode: runtimecfg.ReloadBootstrapOnly},
		},
	}); err != nil {
		t.Fatal(err)
	}
	return col
}

func TestParseSettingsDefaultsAndDataDir(t *testing.T) {
	defaults, err := store.ParseSettings(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("ParseSettings empty: %v", err)
	}
	if defaults.DataDir != store.DefaultDataDir || defaults.MasterKey != "" || defaults.SyncInterval != store.DefaultSyncInterval {
		t.Fatalf("unexpected default settings: %+v", defaults)
	}

	custom, err := store.ParseSettings(t.Context(), configport.Values{
		"DATA_DIR":             "/var/lib/dokidoki",
		"CONFIG_MASTER_KEY":    "cluster-key",
		"CONFIG_MASTER_KEY_ID": "k2",
		"CONFIG_SYNC_INTERVAL": "2s",
	})
	if err != nil {
		t.Fatalf("ParseSettings custom: %v", err)
	}
	if custom.DataDir != "/var/lib/dokidoki" || custom.MasterKey != "cluster-key" || custom.MasterKeyID != "k2" {
		t.Fatalf("unexpected custom settings: %+v", custom)
	}
}

func TestSingleNodeZeroConfigAutoMasterKeyEncryptsTopologyAndSurvivesRestart(t *testing.T) {
	dataDir := t.TempDir()
	dbPath := filepath.Join(dataDir, "control.db")
	ep := storageport.Endpoint{
		ID:       "control_local",
		Driver:   "sqlite",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal,
		Path:     dbPath,
	}

	settings, err := store.ParseSettings(t.Context(), configport.Values{
		"DATA_DIR": dataDir,
	})
	if err != nil {
		t.Fatalf("ParseSettings: %v", err)
	}

	svc1, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterSingleNode,
		Endpoint:    ep,
		Schemas:     newTopologySchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    settings,
	})
	if err != nil {
		t.Fatalf("NewService svc1: %v", err)
	}

	// Verify NewService did not touch disk during registration; master.key is generated on Init.
	keyPath := filepath.Join(dataDir, "master.key")
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatalf("expected master.key not to exist before Unit.Init, stat err=%v", err)
	}

	app1, err := host.New(host.Plan{
		Units: []host.Unit{svc1.Unit("system.controlconfig.store")},
	}, host.Options{})
	if err != nil {
		t.Fatalf("host.New app1: %v", err)
	}
	if err := app1.Start(t.Context()); err != nil {
		t.Fatalf("app1.Start: %v", err)
	}

	defer func() { _ = app1.Stop(t.Context()) }()
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("expected auto-generated master.key: %v", err)
	}
	// Windows enforces the service identity DACL in TestMasterKeyProtectedDACL.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Fatalf("expected master.key perm 0600, got %04o", perm)
	}

	rawSnap := svc1.SubscribeNamespace("system.topology")
	var receivedRaw atomic.Value
	unsub := rawSnap.WatchRaw(func(raw []byte, version int64) {
		receivedRaw.Store(string(raw))
	})
	defer unsub()

	storesPlain := `{"pg_main":{"id":"pg_main","driver":"postgresql","password":"ultra-secret-password"}}`
	bindingsPlain := `{"config":"control_local","default":"pg_main"}`
	v0 := int64(0)
	putRec, err := svc1.PutNamespace(t.Context(), "system.topology", map[string]any{
		"stores_json":   storesPlain,
		"bindings_json": bindingsPlain,
	}, runtimecfg.PutNamespaceOptions{ExpectedVersion: &v0, ActorAccountID: "admin-1"})
	if err != nil {
		t.Fatalf("PutNamespace system.topology: %v", err)
	}
	if putRec.Values["stores_json"] != schemas.RedactedSentinel {
		t.Fatalf("expected PutNamespace response to redact stores_json, got %+v", putRec.Values)
	}
	if strings.Contains(string(putRec.RawJSON), "ultra-secret-password") || strings.Contains(string(putRec.RawJSON), "enc:v1:") {
		t.Fatalf("expected redacted RawJSON on PutNamespace admin DTO, got %s", string(putRec.RawJSON))
	}

	// Admin GetNamespace must redact stores_json.
	adminRec, found, err := svc1.GetNamespace(t.Context(), "system.topology")
	if err != nil || !found {
		t.Fatalf("GetNamespace failed: found=%v err=%v", found, err)
	}
	if adminRec.Values["stores_json"] != schemas.RedactedSentinel {
		t.Fatalf("expected admin GetNamespace to redact stores_json, got %+v", adminRec.Values)
	}
	if strings.Contains(string(adminRec.RawJSON), "ultra-secret-password") || strings.Contains(string(adminRec.RawJSON), "enc:v1:") {
		t.Fatalf("expected admin GetNamespace RawJSON to stay redacted, got %s", string(adminRec.RawJSON))
	}

	// Subscriber receives decrypted plaintext stores_json.
	subText, _ := receivedRaw.Load().(string)
	var subDoc map[string]string
	if err := json.Unmarshal([]byte(subText), &subDoc); err != nil {
		t.Fatalf("unmarshal subscriber payload %q: %v", subText, err)
	}
	if subDoc["stores_json"] != storesPlain || subDoc["bindings_json"] != bindingsPlain {
		t.Fatalf("unexpected subscriber decrypted payload: %+v", subDoc)
	}

	// GetRaw returns decrypted plaintext stores_json.
	rawBytes, ver, ok, err := svc1.GetRaw(t.Context(), "system.topology")
	if err != nil || !ok || ver != 1 {
		t.Fatalf("GetRaw failed: ok=%v ver=%d err=%v", ok, ver, err)
	}
	var rawDoc map[string]string
	if err := json.Unmarshal(rawBytes, &rawDoc); err != nil {
		t.Fatalf("unmarshal GetRaw: %v", err)
	}
	if rawDoc["stores_json"] != storesPlain {
		t.Fatalf("expected decrypted stores_json from GetRaw, got %q", rawDoc["stores_json"])
	}

	// Disk row must be encrypted with enc:v1: and never contain plaintext password.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rawDB.Close()
	var persisted string
	if err := rawDB.QueryRow(`SELECT raw_json FROM control_config_namespaces WHERE namespace = 'system.topology'`).Scan(&persisted); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(persisted, "ultra-secret-password") || !strings.Contains(persisted, "enc:v1:") {
		t.Fatalf("expected encrypted stores_json on disk, got %s", persisted)
	}

	if err := app1.Stop(t.Context()); err != nil {
		t.Fatalf("app1.Stop: %v", err)
	}

	// Simulate process restart with empty CONFIG_MASTER_KEY; svc2 must reload master.key and decrypt.
	svc2, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterSingleNode,
		Endpoint:    ep,
		Schemas:     newTopologySchemas(t),
		LocalPolicy: configport.NewLocalKeyPolicy(nil),
		Settings:    settings,
	})
	if err != nil {
		t.Fatalf("NewService svc2: %v", err)
	}
	app2, err := host.New(host.Plan{
		Units: []host.Unit{svc2.Unit("system.controlconfig.store")},
	}, host.Options{})
	if err != nil {
		t.Fatalf("host.New app2: %v", err)
	}
	if err := app2.Start(t.Context()); err != nil {
		t.Fatalf("app2.Start: %v", err)
	}
	defer func() { _ = app2.Stop(t.Context()) }()

	reloadedBytes, reloadedVer, reloadedFound, err := svc2.GetRaw(t.Context(), "system.topology")
	if err != nil || !reloadedFound || reloadedVer != 1 {
		t.Fatalf("svc2 GetRaw after restart failed: found=%v ver=%d err=%v", reloadedFound, reloadedVer, err)
	}
	var reloadedDoc map[string]string
	if err := json.Unmarshal(reloadedBytes, &reloadedDoc); err != nil {
		t.Fatal(err)
	}
	if reloadedDoc["stores_json"] != storesPlain {
		t.Fatalf("expected decrypted stores_json after restart, got %q", reloadedDoc["stores_json"])
	}
}

func TestStatelessClusterModeFailsClosedWithoutMasterKey(t *testing.T) {
	dataDir := t.TempDir()
	ep := storageport.Endpoint{
		ID:       "ctrl_pg",
		Driver:   "postgresql",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityNetworkShared,
		URI:      "postgresql://u:p@pg:5432/ctrl",
	}
	_, err := store.NewService(store.Options{
		ClusterMode: storageport.ClusterStatelessHA,
		Endpoint:    ep,
		Schemas:     newTopologySchemas(t),
		Settings:    store.Settings{DataDir: dataDir, MasterKey: ""},
	})
	if !errors.Is(err, ctrlcrypto.ErrMissingMasterKey) {
		t.Fatalf("expected ErrMissingMasterKey in stateless_ha mode, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dataDir, "master.key")); !os.IsNotExist(statErr) {
		t.Fatalf("stateless_ha mode must never auto-generate local master.key, statErr=%v", statErr)
	}
}

func TestFailingNamespaceWatcherDoesNotBlockFlagsOrOtherNamespaces(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "hol.db")
	ep := storageport.Endpoint{
		ID: "control_local", Driver: "sqlite", Kind: storageport.KindRelational,
		Locality: storageport.LocalityEmbeddedLocal, Path: dbPath,
	}
	makeSchemas := func() *schemas.Collection {
		col := newTestSchemas(t)
		if err := col.AddSchema(runtimecfg.SchemaSpec{
			Namespace: "system.topology",
			Owner:     "system.storage",
			Fields: []runtimecfg.FieldSpec{
				{Key: "stores_json", Type: runtimecfg.TypeString, Default: "{}", HotReload: true, ReloadMode: runtimecfg.ReloadHot},
				{Key: "bindings_json", Type: runtimecfg.TypeString, Default: "{}", HotReload: true, ReloadMode: runtimecfg.ReloadHot},
			},
		}); err != nil {
			t.Fatal(err)
		}
		return col
	}
	settings := store.Settings{MasterKey: "test-hol-key", MasterKeyID: "v1"}
	bA := store.NewSQLiteBackend(dbPath)
	bB := store.NewSQLiteBackend(dbPath)
	if err := bA.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bA.Close(t.Context()) }()
	if err := bB.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bB.Close(t.Context()) }()

	podA, err := store.NewService(store.Options{Endpoint: ep, Backend: bA, Schemas: makeSchemas(), Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	podB, err := store.NewService(store.Options{Endpoint: ep, Backend: bB, Schemas: makeSchemas(), Settings: settings})
	if err != nil {
		t.Fatal(err)
	}

	// Create flag and warm Pod B's evaluation before any failure.
	if _, err := podA.CreateFlag(t.Context(), runtimecfg.CreateFlagInput{
		Key: "emergency.kill", Enabled: true, RolloutPercent: 100, ActorAccountID: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := podB.SyncNow(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !runtimecfg.IsEnabled(t.Context(), podB, "emergency.kill", runtimecfg.FlagSubject{UID: 1}, false) {
		t.Fatal("expected flag initially enabled on Pod B")
	}

	// Register a failing checked watcher on system.topology and a healthy snapshot on integrations.sample.
	var failTop atomic.Bool
	failTop.Store(true)
	topSnap := podB.SubscribeNamespace("system.topology").(runtimecfg.CheckedRawSnapshot)
	var topApplied atomic.Int64
	unsubTop := topSnap.WatchRawChecked(func(_ context.Context, _ []byte, ver int64) error {
		if failTop.Load() {
			return errors.New("topology endpoint unreachable")
		}
		topApplied.Store(ver)
		return nil
	})
	defer unsubTop()

	sampleSnap := runtimecfg.NewSnapshot(podB, "integrations.sample", sampleCfg{Enabled: true})

	// Pod A commits failing topology update, then healthy namespace update, then emergency kill switch.
	if _, err := podA.PutNamespace(t.Context(), "system.topology", map[string]any{"stores_json": `{"a":1}`, "bindings_json": `{}`}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := podA.PutNamespace(t.Context(), "integrations.sample", map[string]any{"enabled": false}, runtimecfg.PutNamespaceOptions{ActorAccountID: "admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := podA.SetKillSwitch(t.Context(), "emergency.kill", true, "admin", "sev1"); err != nil {
		t.Fatal(err)
	}

	// Pod B SyncNow reports the topology failure, yet STILL applies integrations.sample and emergency.kill!
	if _, err := podB.SyncNow(t.Context()); err == nil {
		t.Fatal("expected SyncNow error while system.topology checked watcher fails")
	}
	if sampleSnap.Get().Enabled {
		t.Fatal("head-of-line blocking: healthy integrations.sample update was blocked by system.topology failure")
	}
	flagRes, err := podB.Evaluate(t.Context(), "emergency.kill", runtimecfg.FlagSubject{UID: 1})
	if err != nil || !flagRes.KillSwitched || flagRes.Enabled {
		t.Fatalf("head-of-line blocking: emergency kill switch was blocked by system.topology failure: %+v err=%v", flagRes, err)
	}

	// Once system.topology recovers, the next SyncNow converges it cleanly without needing a new journal event.
	failTop.Store(false)
	if _, err := podB.SyncNow(t.Context()); err != nil {
		t.Fatalf("expected recovery SyncNow to succeed, got %v", err)
	}
	if topApplied.Load() != 1 {
		t.Fatalf("expected system.topology v1 applied after recovery, got %d", topApplied.Load())
	}
}

type spyPushBackend struct {
	store.Backend
	watchCalls atomic.Int32
	watchCh    chan struct{}
}

func (b *spyPushBackend) WatchPush(ctx context.Context, _ func(int64)) error {
	b.watchCalls.Add(1)
	select {
	case b.watchCh <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil
}

func TestControlConfigOneShotSkipsBackgroundWatchLoops(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "control.db")

	newSpyService := func() (*store.Service, *spyPushBackend) {
		spy := &spyPushBackend{
			Backend: store.NewSQLiteBackend(dbPath),
			watchCh: make(chan struct{}, 1),
		}
		svc, err := store.NewService(store.Options{
			ClusterMode: storageport.ClusterSingleNode,
			Backend:     spy,
			Schemas:     newTestSchemas(t),
			Settings:    store.Settings{DataDir: dir},
		})
		if err != nil {
			t.Fatalf("NewService: %v", err)
		}
		return svc, spy
	}

	// One-shot host (used by datamaintain / assemble.RunOnce) hydrates snapshots
	// without spawning WatchPush or periodic sync background tasks.
	oneShotSvc, oneShotSpy := newSpyService()
	oneShotApp, err := host.New(host.Plan{Units: []host.Unit{oneShotSvc.Unit("system.controlconfig.store")}}, host.Options{OneShot: true})
	if err != nil {
		t.Fatalf("host.New one-shot: %v", err)
	}
	if err := oneShotApp.Start(t.Context()); err != nil {
		t.Fatalf("one-shot Start: %v", err)
	}
	if err := oneShotSvc.Ping(t.Context()); err != nil {
		t.Fatalf("one-shot Ping: %v", err)
	}
	if tasks := oneShotApp.ActiveTasks(); len(tasks) != 0 {
		t.Fatalf("one-shot host spawned unexpected background tasks: %+v", tasks)
	}
	if oneShotSpy.watchCalls.Load() != 0 {
		t.Fatalf("one-shot host called WatchPush %d times, want 0", oneShotSpy.watchCalls.Load())
	}
	if err := oneShotApp.Stop(t.Context()); err != nil {
		t.Fatalf("one-shot Stop: %v", err)
	}

	// Supervised host (default for server/workers) starts WatchPush and sync loop.
	supSvc, supSpy := newSpyService()
	supApp, err := host.New(host.Plan{Units: []host.Unit{supSvc.Unit("system.controlconfig.store")}}, host.Options{})
	if err != nil {
		t.Fatalf("host.New supervised: %v", err)
	}
	if err := supApp.Start(t.Context()); err != nil {
		t.Fatalf("supervised Start: %v", err)
	}
	select {
	case <-supSpy.watchCh:
	case <-t.Context().Done():
		t.Fatal("supervised host did not start WatchPush")
	}
	if err := supApp.Stop(t.Context()); err != nil {
		t.Fatalf("supervised Stop: %v", err)
	}
}
