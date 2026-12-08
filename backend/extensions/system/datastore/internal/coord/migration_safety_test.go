package coord

import (
	"context"
	"errors"
	ds "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storage "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"strings"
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
