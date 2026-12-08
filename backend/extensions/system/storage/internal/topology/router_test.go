package topology_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	storageport "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/extensions/system/storage/internal/topology"
)

func baseSingleNodeTopology() storageport.Topology {
	return storageport.Topology{
		Version:     0,
		ClusterMode: storageport.ClusterSingleNode,
		Stores: map[string]storageport.Endpoint{
			"control_local": {
				ID:       "control_local",
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     "./data/control.db",
			},
			"data_local": {
				ID:       "data_local",
				Driver:   "sqlite",
				Kind:     storageport.KindRelational,
				Locality: storageport.LocalityEmbeddedLocal,
				Path:     "./data/data.db",
			},
		},
		Bindings: storageport.Bindings{
			Config:  "control_local",
			Default: "data_local",
		},
	}
}

func TestDynamicRouterApplyNotifiesSubscribersAndEnforcesTier0Immutability(t *testing.T) {
	initial := baseSingleNodeTopology()
	router := topology.NewDynamicRouter(initial)

	if router.BootstrapConfigStoreID() != "control_local" {
		t.Fatalf("BootstrapConfigStoreID = %q, want control_local", router.BootstrapConfigStoreID())
	}

	var calls atomic.Int32
	var lastVersion atomic.Int64
	unsub := router.Subscribe(func(top storageport.Topology) {
		calls.Add(1)
		lastVersion.Store(top.Version)
	})

	// Reject replacing Bindings.Config.
	badBinding := router.Snapshot()
	badBinding.Bindings.Config = "data_local"
	if err := router.Apply(badBinding); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock when changing Bindings.Config, got %v", err)
	}

	// Reject deleting Tier-0 Config store.
	deletedCfg := router.Snapshot()
	delete(deletedCfg.Stores, "control_local")
	if err := router.Apply(deletedCfg); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock when removing Tier-0 config store, got %v", err)
	}

	// Reject modifying Tier-0 Config store endpoint path.
	mutatedCfg := router.Snapshot()
	ep := mutatedCfg.Stores["control_local"]
	ep.Path = "/tmp/hijacked.db"
	mutatedCfg.Stores["control_local"] = ep
	if err := router.Apply(mutatedCfg); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock when mutating Tier-0 config endpoint, got %v", err)
	}

	// Reject mutating ClusterMode at runtime.
	mutatedMode := router.Snapshot()
	mutatedMode.ClusterMode = storageport.ClusterStatelessHA
	if err := router.Apply(mutatedMode); !errors.Is(err, storageport.ErrBootstrapStoreLock) {
		t.Fatalf("expected ErrBootstrapStoreLock when mutating ClusterMode, got %v", err)
	}

	// Reject invalid topology reference.
	badRef := router.Snapshot()
	badRef.Bindings.Default = "nonexistent"
	if err := router.Apply(badRef); !errors.Is(err, storageport.ErrStoreNotFound) {
		t.Fatalf("expected ErrStoreNotFound on broken reference, got %v", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("rejected Apply calls must not notify subscribers, got %d", calls.Load())
	}

	// Valid Apply updates snapshot and notifies subscriber once.
	next := router.Snapshot()
	next.Version = 2
	next.Stores["pg_main"] = storageport.Endpoint{
		ID:       "pg_main",
		Driver:   "postgresql",
		Kind:     storageport.KindRelational,
		Locality: storageport.LocalityNetworkShared,
		URI:      "postgresql://u:secret@pg:5432/app",
	}
	next.Bindings.Default = "pg_main"
	if err := router.Apply(next); err != nil {
		t.Fatalf("valid Apply failed: %v", err)
	}
	if calls.Load() != 1 || lastVersion.Load() != 2 {
		t.Fatalf("expected 1 callback at version 2, got calls=%d ver=%d", calls.Load(), lastVersion.Load())
	}
	defEP, ok := router.ResolveRole(storageport.RoleDefault)
	if !ok || defEP.ID != "pg_main" {
		t.Fatalf("expected resolved default pg_main, got %+v ok=%v", defEP, ok)
	}

	// Applying identical topology is a no-op and does not fire duplicate callbacks.
	if err := router.Apply(next); err != nil {
		t.Fatalf("idempotent Apply failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected no duplicate callback on identical Apply, got %d", calls.Load())
	}

	// Unsubscribe stops further notifications.
	unsub()
	unsub() // idempotent
	next.Version = 3
	if err := router.Apply(next); err != nil {
		t.Fatalf("Apply v3 failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("unsubscribed callback should not run, got %d", calls.Load())
	}
}

func TestDynamicRouterConcurrentReadsAndApplies(t *testing.T) {
	router := topology.NewDynamicRouter(baseSingleNodeTopology())

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			unsub := router.Subscribe(func(top storageport.Topology) {
				_ = top.RedactedView()
			})
			defer unsub()
			for j := range 50 {
				_ = router.Snapshot()
				_, _ = router.ResolveRole(storageport.RoleDefault)
				_ = router.StoresByKind(storageport.KindRelational)
				_ = router.RedactedView()
				if j%10 == 0 {
					next := router.Snapshot()
					next.Version = int64(id*100 + j + 1)
					_ = router.Apply(next)
				}
			}
		}(i)
	}
	wg.Wait()
}
