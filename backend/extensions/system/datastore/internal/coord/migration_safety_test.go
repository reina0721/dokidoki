package coord

import (
	"context"
	"errors"
	ds "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storage "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"strings"
	"sync"
	"testing"
	"time"
)

func (b *memBackend) ScanSequences(ctx context.Context, owner string, fn func(string, int64) error) error {
	b.state.mu.RLock()
	defer b.state.mu.RUnlock()
	for k, v := range b.state.sequences {
		if key, ok := strings.CutPrefix(k, owner+":"); ok {
			if err := fn(key, v); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func TestCopyIsolationAndSequenceRecovery(t *testing.T) {
	ctx := t.Context()
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.posts"}
	if err := schemas.AddScopedSchema(scope, ds.SchemaSpec{ID: "posts", Collections: []ds.CollectionSpec{{Name: "posts"}}, SequencePrefixes: []string{"number", "floor:"}, Seed: func(ctx context.Context, st ds.Store) error {
		_, err := st.EnsureSequenceAtLeast(ctx, "number", 10)
		return err
	}}); err != nil {
		t.Fatal(err)
	}
	if err := schemas.AddScopedSchema(spi.ConsumerScope{ManifestID: "system.relay"}, ds.SchemaSpec{ID: "shared", Collections: []ds.CollectionSpec{{Name: "events", OwnerField: "producer"}}}); err != nil {
		t.Fatal(err)
	}
	top := newBaseTopology()
	c, router, h, app := setupTestCoordinator(t, top, schemas)
	st, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if _, err := st.EnsureSequenceAtLeast(ctx, "floor:deleted", 42); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct{ col, id, owner string }{{"posts", "a", ""}, {"events", "mine", scope.ManifestID}, {"events", "other", "foreign"}} {
		if err := st.Collection(e.col).InsertOne(ctx, ds.Document{"_id": e.id, "producer": e.owner}); err != nil {
			t.Fatal(err)
		}
	}
	dest := h.stateFor(top.Stores["store_v2"])
	dest.collections["posts"] = map[string]ds.Document{"keep": {"_id": "keep"}}
	dest.collections["events"] = map[string]ds.Document{"elsewhere": {"_id": "elsewhere", "producer": "else"}}
	dest.sequences["domains.posts:number"] = 55
	req := storage.MigrationRequest{ScopeKind: "extension", Target: scope.ManifestID, TargetStoreID: "store_v2", CopyOnly: true}
	scans := 0
	h.onScan = func(ep storage.Endpoint, col string) error {
		if ep.ID == "store_v1" && col == "posts" {
			scans++
		}
		return nil
	}
	if _, err := c.Migrator().ExecuteMigration(ctx, req, "store_v1", "", nil); err != nil {
		t.Fatal(err)
	}
	if scans != 1 || dest.collections["posts"]["keep"] == nil {
		t.Errorf("copy-only scans=%d, rows=%v", scans, dest.collections["posts"])
	}
	if dest.collections["events"]["mine"] == nil || dest.collections["events"]["other"] != nil {
		t.Errorf("shared partition: %v", dest.collections["events"])
	}
	if dest.sequences["domains.posts:floor:deleted"] != 42 || dest.sequences["domains.posts:number"] != 55 {
		t.Errorf("high-water marks: %v", dest.sequences)
	}
	req.CopyOnly = false
	eventWrites := 0
	h.onUpsert = func(ep storage.Endpoint, col string, batch []ds.RawDoc) ([]ds.RawDoc, error) {
		if ep.ID == "store_v2" && col == "events" {
			eventWrites += len(batch)
		}
		return batch, nil
	}
	if _, err := c.Migrator().ExecuteMigration(ctx, req, "store_v1", "", func(context.Context) error {
		next := router.Snapshot()
		next.Version++
		next.Bindings.Extensions[scope.ManifestID] = "store_v2"
		router.Update(next)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if eventWrites != 1 {
		t.Errorf("unchanged event copied %d times", eventWrites)
	}
	if dest.collections["events"]["elsewhere"] == nil || dest.collections["posts"]["keep"] != nil {
		t.Error("prune crossed owner partition or kept deleted rows")
	}
	if n, err := st.NextSequence(ctx, "floor:deleted", 1); err != nil || n != 43 {
		t.Errorf("next=%d %v", n, err)
	}
	next := router.Snapshot()
	next.ClusterMode = storage.ClusterStatelessHA
	next.Version++
	router.Update(next)
	req.TargetStoreID = "store_doc"
	if _, err := c.Migrator().ExecuteMigration(ctx, req, "store_v2", "", nil); !errors.Is(err, storage.ErrMigrationClusterUnsafe) {
		t.Errorf("HA migration not blocked: %v", err)
	}
}

func TestMigrationDigestNormalizesSubMsTTLAndExcludesExpiredRows(t *testing.T) {
	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	liveSubMs := base.Add(time.Hour).Add(123456 * time.Microsecond) // PG microsecond precision
	liveMs := liveSubMs.Truncate(time.Millisecond)                  // SQLite/Mongo ms precision
	expired := base.Add(-time.Second)                               // Already expired before verifyCutoff

	spec := ds.CollectionSpec{
		Name:        "sessions",
		RetentionAt: "expiresAtDate",
	}
	mc := migrationCollection{owner: "domains.sessions", spec: spec}

	srcDigest := new(migrationDigest)
	if err := srcDigest.add(mc.spec, base, []ds.RawDoc{
		{ID: "live-1", Doc: ds.Document{"_id": "live-1", "expiresAtDate": liveSubMs}, ExpiresAt: &liveSubMs},
		{ID: "stale-1", Doc: ds.Document{"_id": "stale-1", "expiresAtDate": expired}, ExpiresAt: &expired},
	}); err != nil {
		t.Fatal(err)
	}
	dstDigest := new(migrationDigest)
	if err := dstDigest.add(mc.spec, base, []ds.RawDoc{
		{ID: "live-1", Doc: ds.Document{"_id": "live-1", "expiresAtDate": liveMs}, ExpiresAt: &liveMs},
	}); err != nil {
		t.Fatal(err)
	}
	if !srcDigest.equal(dstDigest) {
		t.Fatalf("cross-engine TTL digest mismatch: src=(%d,%s) dst=(%d,%s)",
			srcDigest.count, srcDigest.checksum(), dstDigest.count, dstDigest.checksum())
	}
}

type freezeTestRouter struct {
	*liveRouter
	freezeMu   sync.Mutex
	curFreeze  storage.WriteFreeze
	nextID     int
	freezeSubs map[int]func(context.Context, storage.WriteFreeze) error
}

func newFreezeTestRouter(initial storage.Topology) *freezeTestRouter {
	return &freezeTestRouter{
		liveRouter: newLiveRouter(initial),
		freezeSubs: map[int]func(context.Context, storage.WriteFreeze) error{},
	}
}

func (r *freezeTestRouter) SubscribeWriteFreeze(fn func(context.Context, storage.WriteFreeze) error) (storage.WriteFreeze, func()) {
	r.freezeMu.Lock()
	id := r.nextID
	r.nextID++
	r.freezeSubs[id] = fn
	initFreeze := r.curFreeze.Clone()
	r.freezeMu.Unlock()
	return initFreeze, func() {
		r.freezeMu.Lock()
		delete(r.freezeSubs, id)
		r.freezeMu.Unlock()
	}
}

func (r *freezeTestRouter) ApplyWriteFreeze(ctx context.Context, f storage.WriteFreeze) error {
	r.freezeMu.Lock()
	r.curFreeze = f.Clone()
	cbs := make([]func(context.Context, storage.WriteFreeze) error, 0, len(r.freezeSubs))
	for _, fn := range r.freezeSubs {
		cbs = append(cbs, fn)
	}
	r.freezeMu.Unlock()
	for _, fn := range cbs {
		if err := fn(ctx, f.Clone()); err != nil {
			return err
		}
	}
	return nil
}

func TestMultiProcessWriteFreezeParksSiblingWritesOntoTargetAndFencesTimeout(t *testing.T) {
	ctx := t.Context()
	scope := spi.ConsumerScope{ManifestID: "domains.orders"}

	makeSchemas := func() *SchemaCollection {
		sc := NewSchemaCollection()
		if err := sc.AddScopedSchema(scope, ds.SchemaSpec{
			ID:          "orders",
			Collections: []ds.CollectionSpec{{Name: "orders"}},
		}); err != nil {
			t.Fatal(err)
		}
		return sc
	}

	top := newBaseTopology()
	sharedHarness := newMemDriverHarness()
	makeDrivers := func() *DriverCollection {
		dc := NewDriverCollection()
		for _, spec := range []struct {
			id     string
			driver string
		}{
			{"driver.sqlite", "sqlite"},
			{"driver.postgres", "postgresql"},
			{"driver.mongo", "mongodb"},
		} {
			if err := dc.AddDriver(sharedHarness.plugin(spec.id, spec.driver)); err != nil {
				t.Fatal(err)
			}
		}
		return dc
	}

	routerServer := newFreezeTestRouter(top)
	routerWorker := newFreezeTestRouter(top)

	coordServer := New(Options{Topology: routerServer, Drivers: makeDrivers(), Schemas: makeSchemas()})
	coordWorker := New(Options{Topology: routerWorker, Drivers: makeDrivers(), Schemas: makeSchemas(), FreezeParkTimeout: 800 * time.Millisecond})

	serverStore, err := coordServer.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	workerStore, err := coordWorker.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := coordServer.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coordServer.Close(context.Background()) })
	if err := coordWorker.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coordWorker.Close(context.Background()) })

	if err := serverStore.Collection("orders").InsertOne(ctx, ds.Document{"_id": "ord-1", "state": "initial"}); err != nil {
		t.Fatal(err)
	}

	// Simulate sibling worker receiving a write arriving DURING Stage 4 freezing/verifying:
	// the sibling write must NOT touch store_v1, must park briefly, and must commit onto store_v2 on cutover.
	siblingWriteDone := make(chan error, 1)
	req := storage.MigrationRequest{
		ScopeKind:     "extension",
		Target:        scope.ManifestID,
		TargetStoreID: "store_v2",
		OnFreeze: func(fCtx context.Context, freeze storage.WriteFreeze) (func(context.Context), error) {
			freeze.Token = "tok-live-1"
			freeze.ExpiresAt = time.Now().UTC().Add(time.Minute).UnixMilli()
			if err := routerWorker.ApplyWriteFreeze(fCtx, freeze); err != nil {
				return nil, err
			}
			// Launch a concurrent write on sibling worker while frozen on store_v1!
			go func() {
				siblingWriteDone <- workerStore.Collection("orders").InsertOne(ctx, ds.Document{"_id": "ord-sibling-parked", "state": "post-cutover"})
			}()
			time.Sleep(25 * time.Millisecond)
			// Verify sibling write has NOT landed on retiring source store_v1!
			srcState := sharedHarness.stateFor(top.Stores["store_v1"])
			srcState.mu.RLock()
			leaked := srcState.collections["orders"]["ord-sibling-parked"] != nil
			srcState.mu.RUnlock()
			if leaked {
				t.Errorf("sibling write leaked into frozen source store_v1 during Stage 4!")
			}
			return func(uCtx context.Context) {
				_ = routerWorker.ApplyWriteFreeze(uCtx, storage.WriteFreeze{})
			}, nil
		},
	}

	st, err := coordServer.Migrator().ExecuteMigration(ctx, req, "store_v1", "admin-1", func(context.Context) error {
		next := routerServer.Snapshot()
		next.Version++
		next.Bindings.Extensions[scope.ManifestID] = "store_v2"
		routerServer.Update(next)
		routerWorker.Update(next)
		return nil
	})
	if err != nil || st.State != "completed" {
		t.Fatalf("ExecuteMigration failed: st=%+v err=%v", st, err)
	}

	select {
	case wErr := <-siblingWriteDone:
		if wErr != nil {
			t.Fatalf("expected parked sibling write to succeed seamlessly on target store_v2 after cutover, got %v", wErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("parked sibling write did not unblock after cutover")
	}

	// Confirm ord-sibling-parked is in store_v2 and NEVER in retiring store_v1!
	srcState := sharedHarness.stateFor(top.Stores["store_v1"])
	dstState := sharedHarness.stateFor(top.Stores["store_v2"])
	srcState.mu.RLock()
	inSrc := srcState.collections["orders"]["ord-sibling-parked"] != nil
	srcState.mu.RUnlock()
	dstState.mu.RLock()
	inDst := dstState.collections["orders"]["ord-sibling-parked"] != nil
	dstState.mu.RUnlock()
	if inSrc || !inDst {
		t.Fatalf("expected parked sibling write exclusively in target store_v2 (inSrc=%v, inDst=%v)", inSrc, inDst)
	}

	// Negative control: if remote freeze remains active beyond FreezeParkTimeout without cutover, sibling write is fenced with ErrWriteFrozen.
	coordWorkerFastTimeout := New(Options{Topology: routerWorker, Drivers: makeDrivers(), Schemas: makeSchemas(), FreezeParkTimeout: 40 * time.Millisecond})
	fastWorkerStore, err := coordWorkerFastTimeout.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := coordWorkerFastTimeout.Init(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coordWorkerFastTimeout.Close(context.Background()) })

	if err := routerWorker.ApplyWriteFreeze(ctx, storage.WriteFreeze{
		Token:         "tok-stalled",
		ScopeKind:     "extension",
		Target:        scope.ManifestID,
		SourceStoreID: "store_v2",
		ExpiresAt:     time.Now().UTC().Add(time.Minute).UnixMilli(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := fastWorkerStore.Collection("orders").InsertOne(ctx, ds.Document{"_id": "ord-blocked"}); !errors.Is(err, ds.ErrWriteFrozen) {
		t.Fatalf("expected stalled freeze to fence sibling write with ErrWriteFrozen, got %v", err)
	}
	_ = routerWorker.ApplyWriteFreeze(ctx, storage.WriteFreeze{})
}
