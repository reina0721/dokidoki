package topology_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

func migrationFixture(t *testing.T, mode storageport.ClusterMode) (*topology.DynamicRouter, *fakeControlAdmin, *fakeMigrator, *topology.Manager) {
	t.Helper()
	top := baseSingleNodeTopology()
	top.ClusterMode = mode
	for _, id := range []string{"control_local", "data_local", "next"} {
		top.Stores[id] = storageport.Endpoint{ID: id, Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, Driver: "postgresql", URI: "postgresql://pg/" + id}
	}
	router := topology.NewDynamicRouter(top)
	adm := newFakeControlAdmin()
	mig := &fakeMigrator{}
	mgr, err := topology.NewManager(topology.ManagerOptions{Router: router, Mutator: router, Admin: adm, Migrator: mig})
	if err != nil {
		t.Fatal(err)
	}
	return router, adm, mig, mgr
}

func TestMigrationStatelessHAFencingAndLocalControlRejection(t *testing.T) {
	// 1. stateless_ha with embedded_local control store MUST refuse before executor.
	for _, copyOnly := range []bool{true, false} {
		top := baseSingleNodeTopology()
		top.ClusterMode = storageport.ClusterStatelessHA
		for _, id := range []string{"data_local", "next"} {
			top.Stores[id] = storageport.Endpoint{ID: id, Kind: storageport.KindRelational, Locality: storageport.LocalityNetworkShared, Driver: "postgresql", URI: "postgresql://pg/" + id}
		}
		r := topology.NewDynamicRouter(top)
		adm := newFakeControlAdmin()
		mig := &fakeMigrator{}
		mgr, err := topology.NewManager(topology.ManagerOptions{Router: r, Mutator: r, Admin: adm, Migrator: mig})
		if err != nil {
			t.Fatal(err)
		}

		_, err = mgr.StartMigration(t.Context(), storageport.MigrationRequest{ScopeKind: "role", Target: "default", TargetStoreID: "next", CopyOnly: copyOnly}, "admin")
		if !errors.Is(err, storageport.ErrMigrationClusterUnsafe) || mig.lastSrc != "" || len(adm.docs) > 0 {
			t.Errorf("copyOnly=%v err=%v executor=%q writes=%d", copyOnly, err, mig.lastSrc, len(adm.docs))
		}
	}

	// 2. stateless_ha with network_shared control store acquires CAS fence in system.migrations, executes migration, and cuts over!
	r, adm, mig, mgr := migrationFixture(t, storageport.ClusterStatelessHA)
	st, err := mgr.StartMigration(t.Context(), storageport.MigrationRequest{ScopeKind: "role", Target: "default", TargetStoreID: "next"}, "admin")
	if err != nil || st.State != "completed" || mig.lastSrc != "data_local" || r.Snapshot().Bindings.Default != "next" {
		t.Fatalf("fenced stateless_ha migration failed: st=%+v err=%v default=%s", st, err, r.Snapshot().Bindings.Default)
	}
	if fenceVal, _ := adm.docs[topology.NamespaceMigrations].Values["activeFenceId"].(string); fenceVal != "" {
		t.Fatalf("expected migration fence to be released after cutover, got %q", fenceVal)
	}
}

func watchWarm(t *testing.T, r storageport.Router, fn func(context.Context, storageport.Topology) (storageport.PreparedTopology, error)) {
	t.Helper()
	host, ok := r.(storageport.PreparingRouter)
	if !ok {
		t.Fatal("router cannot veto publication before persistence")
	}
	_, unsub, err := host.SubscribePrepare(fn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unsub)
}

func TestMigrationWarmBeforePersistenceAndReentrantWatch(t *testing.T) {
	r, a, _, mgr := migrationFixture(t, storageport.ClusterSingleNode)
	syncer := topology.NewSyncer(topology.SyncOptions{Router: r, Mutator: r, Reader: a, Admin: a})
	if err := syncer.Init(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	defer syncer.Quiesce(t.Context())
	var prepared, committed, released, notified int
	warmErr := errors.New("pool unavailable")
	reject := true
	watchWarm(t, r, func(context.Context, storageport.Topology) (storageport.PreparedTopology, error) {
		prepared++
		return storageport.PreparedTopology{Commit: func() { committed++ }, Release: func() { released++ }}, nil
	})
	watchWarm(t, r, func(context.Context, storageport.Topology) (storageport.PreparedTopology, error) {
		if reject {
			return storageport.PreparedTopology{}, warmErr
		}
		return storageport.PreparedTopology{}, nil
	})
	defer r.Subscribe(func(next storageport.Topology) {
		notified++
		if committed != 1 || released != 3 || next.Version != 2 || a.docs[topology.Namespace].Version != 2 {
			t.Error("observer ran before complete publication")
		}
	})()
	req := storageport.MigrationRequest{ScopeKind: "role", Target: "default", TargetStoreID: "next"}
	for _, want := range []error{warmErr, runtimecfg.ErrVersionConflict, nil} {
		a.failConflict = want == runtimecfg.ErrVersionConflict
		st, err := mgr.StartMigration(t.Context(), req, "admin")
		if !errors.Is(err, want) {
			t.Fatalf("migration error %v want %v", err, want)
		}
		reject = false
		if want != nil && (st.State != "failed" || r.Snapshot().Bindings.Default != "data_local" || a.docs[topology.Namespace].Version != 1 || committed != 0 || notified != 0 || released != prepared) {
			t.Fatalf("failed migration leaked state: %+v", st)
		}
	}
	if prepared != 3 || committed != 1 || released != 3 || notified != 1 || r.Snapshot().Bindings.Default != "next" {
		t.Fatalf("prepared=%d committed=%d released=%d notified=%d", prepared, committed, released, notified)
	}
}

func TestStaleTopologyWriterCannotReplaceNewerConfig(t *testing.T) {
	r, a, _, mgr := migrationFixture(t, storageport.ClusterSingleNode)
	a.seedRaw(topology.Namespace, map[string]any{"unseen": "remote"}, 1)
	_, err := mgr.UpdateBindings(t.Context(), storageport.Bindings{Default: "next"}, true, nil, "", "")
	if !errors.Is(err, runtimecfg.ErrVersionConflict) || r.Snapshot().Version != 0 || a.docs[topology.Namespace].Values["unseen"] != "remote" {
		t.Fatalf("stale overwrite err=%v version=%d", err, r.Snapshot().Version)
	}
}

type checkedSnapshot struct {
	*memRawSnapshot
	checked func(context.Context, []byte, int64) error
}

func (s *checkedSnapshot) WatchRawChecked(fn func(context.Context, []byte, int64) error) func() {
	s.checked = fn
	return func() { s.checked = nil }
}

type checkedAdmin struct {
	*fakeControlAdmin
	snap *checkedSnapshot
}

func (a *checkedAdmin) SubscribeNamespace(string) runtimecfg.RawSnapshot { return a.snap }

func TestCheckedReplicaWarmFailureRetryAndStaleDelivery(t *testing.T) {
	r, a, _, _ := migrationFixture(t, storageport.ClusterSingleNode)
	adm := &checkedAdmin{a, &checkedSnapshot{memRawSnapshot: newMemRawSnapshot()}}
	syncer := topology.NewSyncer(topology.SyncOptions{Router: r, Mutator: r, Reader: adm, Admin: adm})
	if err := syncer.Init(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	defer syncer.Quiesce(t.Context())
	if adm.snap.checked == nil {
		t.Fatal("replica watcher cannot reject failed warmup")
	}
	errWarm := errors.New("warm failure")
	fail := true
	watchWarm(t, r, func(context.Context, storageport.Topology) (storageport.PreparedTopology, error) {
		if fail {
			return storageport.PreparedTopology{}, errWarm
		}
		return storageport.PreparedTopology{}, nil
	})
	old := a.docs[topology.Namespace].RawJSON
	values := a.docs[topology.Namespace].Values
	values[topology.FieldBindingsJSON] = `{"default":"next","config":"control_local"}`
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := adm.snap.checked(t.Context(), raw, 2); !errors.Is(err, errWarm) || r.Snapshot().Version != 1 {
		t.Fatalf("failed warmup acknowledged: %v", err)
	}
	fail = false
	if err := adm.snap.checked(t.Context(), raw, 2); err != nil {
		t.Fatal(err)
	}
	if err := adm.snap.checked(t.Context(), old, 1); err != nil {
		t.Fatal(err)
	}
	if r.Snapshot().Version != 2 || r.Snapshot().Bindings.Default != "next" {
		t.Fatal("stale delivery reversed cutover")
	}
}

type postCommitAdmin struct{ *fakeControlAdmin }

func (a postCommitAdmin) PutNamespace(ctx context.Context, ns string, values map[string]any, opts runtimecfg.PutNamespaceOptions) (runtimecfg.NamespaceRecord, error) {
	rec, err := a.fakeControlAdmin.PutNamespace(ctx, ns, values, opts)
	if err != nil {
		return rec, err
	}
	return rec, runtimecfg.ErrUnavailable
}
func TestWarmCommittedRevisionPrecedesUnfreeze(t *testing.T) {
	r, a, mig, _ := migrationFixture(t, storageport.ClusterSingleNode)
	mgr, err := topology.NewManager(topology.ManagerOptions{Router: r, Mutator: r, Admin: postCommitAdmin{a}, Migrator: mig})
	if err != nil {
		t.Fatal(err)
	}
	_, err = mgr.StartMigration(t.Context(), storageport.MigrationRequest{ScopeKind: "role", Target: "default", TargetStoreID: "next"}, "")
	if !errors.Is(err, runtimecfg.ErrUnavailable) || r.Snapshot().Bindings.Default != "next" || r.Snapshot().Version != 1 {
		t.Fatalf("post-commit error left writes on old store: err=%v router=%+v", err, r.RedactedView())
	}
}

func TestWarmStatusViewRedactsDriverErrorsAndDuringCutover(t *testing.T) {
	r, a, _, _ := migrationFixture(t, storageport.ClusterSingleNode)
	reports := topology.NewSlotReporterCollection()
	switched := false
	if err := reports.AddSlotReporter(storageport.SlotStatusReporter{ID: "pools", Report: func() []storageport.SlotStatus {
		if !switched {
			switched = true
			next := r.Snapshot()
			next.Version++
			next.Bindings.Default = "next"
			if err := r.Apply(next); err != nil {
				t.Fatal(err)
			}
		}
		return []storageport.SlotStatus{{StoreID: "next", LastSwapError: "dial postgres://user:secret@remote"}}
	}}); err != nil {
		t.Fatal(err)
	}
	mgr, err := topology.NewManager(topology.ManagerOptions{Router: r, Mutator: r, Admin: a, SlotReporters: reports})
	if err != nil {
		t.Fatal(err)
	}
	v := mgr.RedactedView()
	if v.Bindings.Default != v.Slots[0].StoreID || v.Slots[0].LastSwapError == "" || strings.Contains(v.Slots[0].LastSwapError, "secret") {
		t.Fatalf("mixed version or leaked credential: version=%d", v.Version)
	}
}
