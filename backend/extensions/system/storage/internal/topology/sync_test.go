package topology_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type memRawSnapshot struct {
	mu       sync.Mutex
	raw      []byte
	version  int64
	nextID   uint64
	watchers map[uint64]func([]byte, int64)
}

func newMemRawSnapshot() *memRawSnapshot {
	return &memRawSnapshot{watchers: map[uint64]func([]byte, int64){}}
}

func (s *memRawSnapshot) Raw() ([]byte, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.raw...), s.version
}

func (s *memRawSnapshot) WatchRaw(fn func([]byte, int64)) func() {
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.watchers[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.watchers, id)
		s.mu.Unlock()
	}
}

func (s *memRawSnapshot) publish(raw []byte, version int64) {
	s.mu.Lock()
	s.raw = append([]byte(nil), raw...)
	s.version = version
	cbs := make([]func([]byte, int64), 0, len(s.watchers))
	for _, fn := range s.watchers {
		cbs = append(cbs, fn)
	}
	s.mu.Unlock()
	for _, fn := range cbs {
		fn(append([]byte(nil), raw...), version)
	}
}

// fakeControlAdmin implements runtimecfg.AdminStore + SnapshotProvider in memory for zero-SDK testing.
type fakeControlAdmin struct {
	mu           sync.Mutex
	docs         map[string]runtimecfg.NamespaceRecord
	snaps        map[string]*memRawSnapshot
	lastPutKeys  map[string][]string
	failConflict bool
}

func newFakeControlAdmin() *fakeControlAdmin {
	return &fakeControlAdmin{
		docs:        map[string]runtimecfg.NamespaceRecord{},
		snaps:       map[string]*memRawSnapshot{},
		lastPutKeys: map[string][]string{},
	}
}

func (f *fakeControlAdmin) seedRaw(namespace string, values map[string]any, version int64) {
	raw, _ := json.Marshal(values)
	f.mu.Lock()
	f.docs[namespace] = runtimecfg.NamespaceRecord{
		Namespace: namespace,
		Version:   version,
		Values:    runtimecfg.CloneValues(values),
		RawJSON:   raw,
	}
	snap := f.snaps[namespace]
	f.mu.Unlock()
	if snap != nil {
		snap.publish(raw, version)
	}
}

func (f *fakeControlAdmin) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.docs[namespace]
	if !ok {
		return nil, 0, false, nil
	}
	return append([]byte(nil), rec.RawJSON...), rec.Version, true, nil
}

func (f *fakeControlAdmin) SubscribeNamespace(namespace string) runtimecfg.RawSnapshot {
	f.mu.Lock()
	snap, ok := f.snaps[namespace]
	if !ok {
		snap = newMemRawSnapshot()
		f.snaps[namespace] = snap
	}
	rec, found := f.docs[namespace]
	f.mu.Unlock()
	if found {
		snap.publish(rec.RawJSON, rec.Version)
	}
	return snap
}

func (f *fakeControlAdmin) Evaluate(context.Context, string, runtimecfg.FlagSubject) (runtimecfg.FlagResult, error) {
	return runtimecfg.FlagResult{Reason: "not_found"}, nil
}

func (f *fakeControlAdmin) ListSchemas() []runtimecfg.SchemaSpec {
	return []runtimecfg.SchemaSpec{topology.SchemaSpec()}
}

func (f *fakeControlAdmin) LookupSchema(ns string) (runtimecfg.SchemaSpec, bool) {
	if ns == topology.Namespace {
		return topology.SchemaSpec(), true
	}
	return runtimecfg.SchemaSpec{}, false
}

func (f *fakeControlAdmin) ClusterStatus() runtimecfg.ClusterStatus { return runtimecfg.ClusterStatus{} }
func (f *fakeControlAdmin) Reload(context.Context) (runtimecfg.ClusterStatus, error) {
	return runtimecfg.ClusterStatus{}, nil
}

func (f *fakeControlAdmin) GetNamespace(_ context.Context, namespace string) (runtimecfg.NamespaceRecord, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rec, ok := f.docs[namespace]
	return rec, ok, nil
}

func (f *fakeControlAdmin) PutNamespace(_ context.Context, namespace string, values map[string]any, opts runtimecfg.PutNamespaceOptions) (runtimecfg.NamespaceRecord, error) {
	f.mu.Lock()
	if _, hasLocked := values[topology.FieldClusterMode]; hasLocked {
		f.mu.Unlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrFieldLockedLocal
	}
	if f.failConflict {
		f.failConflict = false
		f.mu.Unlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrVersionConflict
	}
	cur, exists := f.docs[namespace]
	var curVer int64
	if exists {
		curVer = cur.Version
	}
	if opts.ExpectedVersion != nil && *opts.ExpectedVersion != curVer {
		f.mu.Unlock()
		return runtimecfg.NamespaceRecord{}, runtimecfg.ErrVersionConflict
	}
	nextVer := curVer + 1
	raw, err := json.Marshal(values)
	if err != nil {
		f.mu.Unlock()
		return runtimecfg.NamespaceRecord{}, err
	}
	rec := runtimecfg.NamespaceRecord{
		Namespace:  namespace,
		Version:    nextVer,
		Values:     runtimecfg.CloneValues(values),
		RawJSON:    raw,
		UpdatedBy:  opts.ActorAccountID,
		ChangeNote: opts.ChangeNote,
	}
	f.docs[namespace] = rec
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	f.lastPutKeys[namespace] = keys
	snap := f.snaps[namespace]
	f.mu.Unlock()

	if snap != nil {
		snap.publish(raw, nextVer)
	}
	return rec, nil
}

func (f *fakeControlAdmin) ListNamespaceRevisions(context.Context, string, int, int) ([]runtimecfg.NamespaceRevision, int64, error) {
	return nil, 0, nil
}
func (f *fakeControlAdmin) RollbackNamespace(context.Context, string, int64, string, string) (runtimecfg.NamespaceRecord, error) {
	return runtimecfg.NamespaceRecord{}, errors.New("unused")
}
func (f *fakeControlAdmin) ListFlags(context.Context, int, int) ([]runtimecfg.FeatureFlag, int64, error) {
	return nil, 0, nil
}
func (f *fakeControlAdmin) GetFlag(context.Context, string) (runtimecfg.FeatureFlag, bool, error) {
	return runtimecfg.FeatureFlag{}, false, nil
}
func (f *fakeControlAdmin) CreateFlag(context.Context, runtimecfg.CreateFlagInput) (runtimecfg.FeatureFlag, error) {
	return runtimecfg.FeatureFlag{}, errors.New("unused")
}
func (f *fakeControlAdmin) UpdateFlag(context.Context, string, runtimecfg.PatchFlagInput) (runtimecfg.FeatureFlag, error) {
	return runtimecfg.FeatureFlag{}, errors.New("unused")
}
func (f *fakeControlAdmin) DeleteFlag(context.Context, string, string, string) error {
	return errors.New("unused")
}
func (f *fakeControlAdmin) SetKillSwitch(context.Context, string, bool, string, string) (runtimecfg.FeatureFlag, error) {
	return runtimecfg.FeatureFlag{}, errors.New("unused")
}

func TestSyncerSeedsOnFirstBootAndAppliesLiveReplicaUpdates(t *testing.T) {
	router := topology.NewDynamicRouter(baseSingleNodeTopology())
	admin := newFakeControlAdmin()
	syncer := topology.NewSyncer(topology.SyncOptions{
		Router:  router,
		Mutator: router,
		Reader:  admin,
		Admin:   admin,
	})

	app, err := host.New(host.Plan{
		Units: []host.Unit{{
			ID:      "system.storage.sync",
			Init:    syncer.Init,
			Quiesce: syncer.Quiesce,
		}},
	}, host.Options{})
	if err != nil {
		t.Fatalf("host.New: %v", err)
	}
	if err := app.Start(t.Context()); err != nil {
		t.Fatalf("app.Start: %v", err)
	}
	defer func() { _ = app.Stop(t.Context()) }()

	// Initial bootstrap topology was seeded to ConfigStore and version synced to 1.
	if router.Snapshot().Version != 1 {
		t.Fatalf("expected router version 1 after seed, got %d", router.Snapshot().Version)
	}
	raw, ver, found, err := admin.GetRaw(t.Context(), topology.Namespace)
	if err != nil || !found || ver != 1 || len(raw) == 0 {
		t.Fatalf("expected seeded system.topology v1, found=%v ver=%d err=%v", found, ver, err)
	}

	// Subscribe downstream engine listener and simulate a replica update pushed via ConfigStore.
	var updatedDefault atomic.Value
	unsub := router.Subscribe(func(top storageport.Topology) {
		if ep, ok := top.ResolveRole(storageport.RoleDefault); ok {
			updatedDefault.Store(ep.ID)
		}
	})
	defer unsub()

	storesJSON, _ := json.Marshal(map[string]storageport.Endpoint{
		"control_local": {
			ID:       "control_local",
			Driver:   "sqlite",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityEmbeddedLocal,
			Path:     "/tampered/ignored.db", // Syncer must keep Tier-0 ConfigStore intact!
		},
		"pg_replica": {
			ID:       "pg_replica",
			Driver:   "postgresql",
			Kind:     storageport.KindRelational,
			Locality: storageport.LocalityNetworkShared,
			URI:      "postgresql://u:p@pg:5432/app",
		},
	})
	bindingsJSON, _ := json.Marshal(storageport.Bindings{
		Config:  "pg_replica", // Syncer must pin Config back to Tier-0 control_local!
		Default: "pg_replica",
	})

	v1 := int64(1)
	if _, err := admin.PutNamespace(t.Context(), topology.Namespace, map[string]any{
		topology.FieldStoresJSON:   string(storesJSON),
		topology.FieldBindingsJSON: string(bindingsJSON),
	}, runtimecfg.PutNamespaceOptions{ExpectedVersion: &v1, ActorAccountID: "replica-b"}); err != nil {
		t.Fatalf("replica PutNamespace failed: %v", err)
	}

	if got, _ := updatedDefault.Load().(string); got != "pg_replica" {
		t.Fatalf("expected subscriber to observe pg_replica, got %q", got)
	}
	snap := router.Snapshot()
	if snap.Version != 2 || snap.Bindings.Config != "control_local" || snap.Stores["control_local"].Path != "./data/control.db" {
		t.Fatalf("expected Tier-0 config store preserved during sync, got %+v", snap)
	}
}

func TestSyncerHydratesExistingPersistedTopologyKeepingTier0ConfigStore(t *testing.T) {
	router := topology.NewDynamicRouter(baseSingleNodeTopology())
	admin := newFakeControlAdmin()

	storesJSON, _ := json.Marshal(map[string]storageport.Endpoint{
		"mongo_main": {
			ID:       "mongo_main",
			Driver:   "mongodb",
			Kind:     storageport.KindDocument,
			Locality: storageport.LocalityNetworkShared,
			URI:      "mongodb://mongo:27017",
			Database: "doki",
		},
	})
	bindingsJSON, _ := json.Marshal(storageport.Bindings{
		Config:  "stale_config_id",
		Default: "mongo_main",
	})
	admin.seedRaw(topology.Namespace, map[string]any{
		topology.FieldStoresJSON:   string(storesJSON),
		topology.FieldBindingsJSON: string(bindingsJSON),
	}, 7)

	syncer := topology.NewSyncer(topology.SyncOptions{
		Router:  router,
		Mutator: router,
		Reader:  admin,
	})
	if err := syncer.Init(t.Context(), nil, nil); err != nil {
		t.Fatalf("syncer.Init: %v", err)
	}
	defer func() { _ = syncer.Quiesce(t.Context()) }()

	snap := router.Snapshot()
	if snap.Version != 7 || snap.Bindings.Config != "control_local" || snap.Bindings.Default != "mongo_main" {
		t.Fatalf("unexpected hydrated topology: %+v", snap)
	}
	if snap.Stores["control_local"].Path != "./data/control.db" {
		t.Fatalf("Tier-0 config store must remain intact, got %+v", snap.Stores["control_local"])
	}
}

func TestSchemaSpecContract(t *testing.T) {
	spec := topology.SchemaSpec()
	if spec.Namespace != "system.topology" || spec.Owner != "system.storage" {
		t.Fatalf("unexpected schema header: %+v", spec)
	}
	byKey := map[string]runtimecfg.FieldSpec{}
	for _, f := range spec.Fields {
		byKey[f.Key] = f
	}
	stores := byKey["stores_json"]
	if !stores.Sensitive || !stores.HotReload || stores.Type != runtimecfg.TypeString {
		t.Fatalf("unexpected stores_json spec: %+v", stores)
	}
	bindings := byKey["bindings_json"]
	if bindings.Sensitive || !bindings.HotReload || bindings.Type != runtimecfg.TypeString {
		t.Fatalf("unexpected bindings_json spec: %+v", bindings)
	}
	mode := byKey["cluster_mode"]
	if !mode.LockedLocal || mode.EffectiveReloadMode() != runtimecfg.ReloadBootstrapOnly {
		t.Fatalf("unexpected cluster_mode spec: %+v", mode)
	}
}

func TestSyncerBootstrapUnnormalizedBindingsDoesNotWedge(t *testing.T) {
	top := baseSingleNodeTopology()
	top.Bindings.Groups = map[string]string{"identity": "", " ": "data_local"}
	router := topology.NewDynamicRouter(top)
	adm := &checkedAdmin{newFakeControlAdmin(), &checkedSnapshot{memRawSnapshot: newMemRawSnapshot()}}
	syncer := topology.NewSyncer(topology.SyncOptions{Router: router, Mutator: router, Reader: adm, Admin: adm})
	if err := syncer.Init(t.Context(), nil, nil); err != nil {
		t.Fatalf("syncer.Init failed: %v", err)
	}
	defer func() { _ = syncer.Quiesce(t.Context()) }()

	raw, ver, found, err := adm.GetRaw(t.Context(), topology.Namespace)
	if err != nil || !found || ver != 1 {
		t.Fatalf("expected seeded v1, found=%v ver=%d err=%v", found, ver, err)
	}
	// Re-delivering persisted v1 (e.g. via SyncNow / Reload) must be a clean no-op, not ErrVersionConflict.
	if err := adm.snap.checked(t.Context(), raw, ver); err != nil {
		t.Fatalf("re-applying seeded topology wedged with error: %v", err)
	}
}
