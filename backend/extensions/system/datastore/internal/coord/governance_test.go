package coord

import (
	"context"
	"strings"
	"testing"
	"time"

	ds "github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	storage "github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
)

func TestStoragePoolReadReplicaStickinessCordonAndGovernanceLifecycle(t *testing.T) {
	ctx := t.Context()
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.accounts"}
	if err := schemas.AddScopedSchema(scope, ds.SchemaSpec{
		ID: "accounts",
		Collections: []ds.CollectionSpec{
			{
				Name:    "accounts",
				Indexes: []ds.IndexSpec{{Name: "email_unique", Keys: []ds.IndexKey{ds.AscKey("email")}, Unique: true}},
			},
		},
		SequencePrefixes: []string{"uid"},
	}); err != nil {
		t.Fatal(err)
	}

	top := newBaseTopology()
	top.Stores["store_replica"] = storage.Endpoint{
		ID:       "store_replica",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityNetworkShared,
		Driver:   "sqlite",
		Path:     "/tmp/rep.db",
	}
	top.Pools = map[string]storage.StoragePool{
		"pool_main": {
			ID:           "pool_main",
			Kind:         storage.KindRelational,
			Primary:      "store_v1",
			ReadReplicas: []string{"store_replica"},
		},
	}
	top.Bindings.Default = "pool_main"

	c, router, h, app := setupTestCoordinator(t, top, schemas)
	st, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	// Seed replica with distinct marker so we can observe whether reads hit primary or replica.
	repState := h.stateFor(top.Stores["store_replica"])
	repState.mu.Lock()
	if repState.collections["accounts"] == nil {
		repState.collections["accounts"] = map[string]ds.Document{}
	}
	repState.collections["accounts"]["u-1"] = ds.Document{
		"_id":          "u-1",
		"email":        "alice@example.com",
		"passwordHash": "argon2id$secret",
		"source":       "replica",
	}
	repState.mu.Unlock()

	// Write to primary: triggers 2s causal stickiness window so immediate read hits primary.
	if err := st.Collection("accounts").InsertOne(ctx, ds.Document{
		"_id":          "u-1",
		"email":        "alice@example.com",
		"passwordHash": "argon2id$secret",
		"source":       "primary",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnsureSequenceAtLeast(ctx, "uid", 100); err != nil {
		t.Fatal(err)
	}

	var got ds.Document
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-1"), ds.FindOneOptions{}, &got); err != nil {
		t.Fatal(err)
	}
	if got["source"] != "primary" {
		t.Fatalf("expected post-write causal stickiness to read from primary, got %v", got["source"])
	}

	// Expire stickiness window -> read routes to replica!
	c.mu.RLock()
	slot := c.slots["domains.accounts"]
	c.mu.RUnlock()
	slot.lastWriteMs.Store(c.now().Add(-10 * time.Second).UnixMilli())

	got = nil
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-1"), ds.FindOneOptions{}, &got); err != nil {
		t.Fatal(err)
	}
	if got["source"] != "replica" {
		t.Fatalf("expected un-sticky read to route to healthy read replica, got %v", got["source"])
	}

	// Cordon replica -> read immediately falls back to primary!
	if view, ok := c.SetNodeCordon("store_replica", true); !ok || view.State != storage.NodeCordoned {
		t.Fatalf("SetNodeCordon failed: ok=%v view=%+v", ok, view)
	}
	got = nil
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-1"), ds.FindOneOptions{}, &got); err != nil {
		t.Fatal(err)
	}
	if got["source"] != "primary" {
		t.Fatalf("expected cordoned replica to fall back to primary, got %v", got["source"])
	}

	// Data Explorer must mask passwordHash with [REDACTED] and reject filtering on sensitive fields.
	cols, err := c.ListExplorerCollections(ctx)
	if err != nil || len(cols) != 1 || cols[0].Collection != "accounts" {
		t.Fatalf("ListExplorerCollections = (%+v, %v)", cols, err)
	}
	res, err := c.QueryExplorerRecords(ctx, storage.ExplorerQueryRequest{Collection: "accounts"})
	if err != nil || res.Total != 1 || res.RedactedFields < 1 || res.Records[0]["passwordHash"] != "[REDACTED]" {
		t.Fatalf("QueryExplorerRecords failed to redact sensitive fields: %+v err=%v", res, err)
	}
	if _, err := c.QueryExplorerRecords(ctx, storage.ExplorerQueryRequest{Collection: "accounts", FilterKey: "passwordHash", FilterVal: "x"}); err == nil {
		t.Fatal("expected filtering on passwordHash to be rejected")
	}

	// Panoramic backup export -> verify -> delete -> restore!
	backupDir := t.TempDir()
	stores, colCount, docCount, err := c.ExportPanoramicDatastores(ctx, backupDir)
	if err != nil || len(stores) == 0 || colCount != 1 || docCount != 1 {
		t.Fatalf("ExportPanoramicDatastores = (%v, %d, %d, %v)", stores, colCount, docCount, err)
	}
	if _, err := st.Collection("accounts").DeleteOne(ctx, ds.Eq("_id", "u-1")); err != nil {
		t.Fatal(err)
	}
	// Insert a rogue post-backup record that did NOT exist when the backup was taken.
	if err := st.Collection("accounts").InsertOne(ctx, ds.Document{
		"_id":   "u-corrupted-post-backup",
		"email": "rogue@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.RestorePanoramicDatastores(ctx, backupDir); err != nil {
		t.Fatalf("RestorePanoramicDatastores: %v", err)
	}
	got = nil
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-1"), ds.FindOneOptions{ReadPrimary: true}, &got); err != nil || got["email"] != "alice@example.com" {
		t.Fatalf("restored record missing: %+v err=%v", got, err)
	}
	var rogue ds.Document
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-corrupted-post-backup"), ds.FindOneOptions{ReadPrimary: true}, &rogue); err == nil {
		t.Fatalf("expected post-backup rogue row to be purged during clean collection restore, but found: %+v", rogue)
	}

	// Sanitized clone into store_v2 with PII anonymization!
	clonedCols, clonedDocs, anonCount, err := c.CloneToEndpoint(ctx, storage.CloneRequest{
		Mode:           storage.CloneFull,
		TargetEndpoint: top.Stores["store_v2"],
		SanitizePII:    true,
	})
	if err != nil || clonedCols != 1 || clonedDocs != 1 || anonCount != 1 {
		t.Fatalf("CloneToEndpoint = (%d, %d, %d, %v)", clonedCols, clonedDocs, anonCount, err)
	}
	clonedDoc := h.stateFor(top.Stores["store_v2"]).collections["accounts"]["u-1"]
	if email, _ := clonedDoc["email"].(string); !strings.HasSuffix(email, "@sandbox.invalid") || clonedDoc["passwordHash"] != "" {
		t.Fatalf("expected PII anonymization on clone target, got %+v", clonedDoc)
	}

	// Fenced stateless_ha live migration + rollback!
	nextTop := router.Snapshot()
	nextTop.ClusterMode = storage.ClusterStatelessHA
	nextTop.Bindings.Default = "store_v1"
	nextTop.Version++
	router.Update(nextTop)

	migStatus, err := c.Migrator().ExecuteMigration(ctx, storage.MigrationRequest{
		ScopeKind:      "role",
		Target:         "default",
		TargetStoreID:  "store_v2",
		ShadowVerify:   true,
		ClusterFenceID: "fence-ha-1",
	}, "store_v1", "admin-1", func(context.Context) error {
		t1 := router.Snapshot()
		t1.Version++
		t1.Bindings.Default = "store_v2"
		router.Update(t1)
		return nil
	})
	if err != nil || migStatus.State != "completed" || !migStatus.CanRollback {
		t.Fatalf("fenced stateless_ha migration failed: status=%+v err=%v", migStatus, err)
	}
	rbStatus, err := c.ControlMigration(ctx, migStatus.ID, storage.MigrationRollback, 0, "admin-1", func(_ context.Context, mig storage.MigrationStatus) error {
		t2 := router.Snapshot()
		t2.Version++
		t2.Bindings.Default = mig.SourceStoreID
		router.Update(t2)
		return nil
	})
	if err != nil || rbStatus.State != "rolled_back" || router.Snapshot().Bindings.Default != "store_v1" {
		t.Fatalf("migration rollback failed: status=%+v err=%v default=%s", rbStatus, err, router.Snapshot().Bindings.Default)
	}
}

func TestMigrateBetweenStoragePoolsAndRollback(t *testing.T) {
	ctx := t.Context()
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.accounts"}
	if err := schemas.AddScopedSchema(scope, ds.SchemaSpec{
		ID:          "accounts",
		Collections: []ds.CollectionSpec{{Name: "accounts"}},
	}); err != nil {
		t.Fatal(err)
	}

	top := newBaseTopology()
	top.Pools = map[string]storage.StoragePool{
		"pool_src": {
			ID:      "pool_src",
			Kind:    storage.KindRelational,
			Primary: "store_v1",
		},
		"pool_dst": {
			ID:      "pool_dst",
			Kind:    storage.KindRelational,
			Primary: "store_v2",
		},
	}
	top.Bindings.Default = "pool_src"

	c, router, _, app := setupTestCoordinator(t, top, schemas)
	st, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	if err := st.Collection("accounts").InsertOne(ctx, ds.Document{"_id": "u-pool-1", "name": "pool-user"}); err != nil {
		t.Fatal(err)
	}

	// Migrate from StoragePool "pool_src" to StoragePool "pool_dst"!
	migStatus, err := c.Migrator().ExecuteMigration(ctx, storage.MigrationRequest{
		ScopeKind:     "role",
		Target:        storage.RoleDefault,
		TargetStoreID: "pool_dst",
	}, "pool_src", "admin-1", func(context.Context) error {
		next := router.Snapshot()
		next.Version++
		next.Bindings.Default = "pool_dst"
		router.Update(next)
		return nil
	})
	if err != nil || migStatus.State != "completed" {
		t.Fatalf("expected pool_src -> pool_dst migration to succeed, got status=%+v err=%v", migStatus, err)
	}
	if st.StoreID() != "store_v2" {
		t.Fatalf("expected active physical store after pool migration to be store_v2, got %q", st.StoreID())
	}

	// Insert a post-cutover document into pool_dst (store_v2) and verify rollback reverse-syncs it to pool_src (store_v1).
	if err := st.Collection("accounts").InsertOne(ctx, ds.Document{"_id": "u-pool-2", "name": "post-cutover"}); err != nil {
		t.Fatal(err)
	}
	rbStatus, err := c.ControlMigration(ctx, migStatus.ID, storage.MigrationRollback, 0, "admin-1", func(_ context.Context, mig storage.MigrationStatus) error {
		next := router.Snapshot()
		next.Version++
		next.Bindings.Default = mig.SourceStoreID
		router.Update(next)
		return nil
	})
	if err != nil || rbStatus.State != "rolled_back" || router.Snapshot().Bindings.Default != "pool_src" {
		t.Fatalf("expected pool rollback to restore Bindings.Default=pool_src, got status=%+v err=%v binding=%q",
			rbStatus, err, router.Snapshot().Bindings.Default)
	}
	var got ds.Document
	if err := st.Collection("accounts").FindOne(ctx, ds.Eq("_id", "u-pool-2"), ds.FindOneOptions{ReadPrimary: true}, &got); err != nil {
		t.Fatalf("expected post-cutover record reverse-synced into pool_src on rollback: %v", err)
	}
}

func TestPrimaryCordonPromotesStandbyPoolGenerationInDatastoreCoordinator(t *testing.T) {
	ctx := t.Context()
	schemas := NewSchemaCollection()
	scope := spi.ConsumerScope{ManifestID: "domains.accounts"}
	if err := schemas.AddScopedSchema(scope, ds.SchemaSpec{
		ID:          "accounts",
		Collections: []ds.CollectionSpec{{Name: "accounts"}},
	}); err != nil {
		t.Fatal(err)
	}

	top := newBaseTopology()
	top.Pools = map[string]storage.StoragePool{
		"pool_ha": {
			ID:       "pool_ha",
			Kind:     storage.KindRelational,
			Primary:  "store_v1",
			Standbys: []string{"store_v2"},
		},
	}
	top.Bindings.Default = "pool_ha"

	c, router, _, app := setupTestCoordinator(t, top, schemas)
	st, err := c.BindStore(scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(context.Background()) })

	if st.StoreID() != "store_v1" {
		t.Fatalf("expected initial primary store_v1, got %q", st.StoreID())
	}

	// Publish topology update cordoning store_v1 -> Coordinator must promote standby store_v2 and mark store_v1 cordoned in health!
	cordonedTop := router.Snapshot()
	cordonedTop.Version++
	cordonedTop.CordonedStores = []string{"store_v1"}
	router.Update(cordonedTop)

	if st.StoreID() != "store_v2" {
		t.Fatalf("expected cordoning store_v1 to promote standby store_v2, got %q", st.StoreID())
	}
	if err := st.Collection("accounts").InsertOne(ctx, ds.Document{"_id": "u-standby", "ok": true}); err != nil {
		t.Fatalf("write to promoted standby failed: %v", err)
	}

	sawCordonedPrimary := false
	for _, nh := range c.NodeHealthStatuses() {
		if nh.StoreID == "store_v1" && nh.State == storage.NodeCordoned && nh.ManualCordon {
			sawCordonedPrimary = true
		}
	}
	if !sawCordonedPrimary {
		t.Fatalf("expected Coordinator.NodeHealthStatuses to reflect topology-cordoned store_v1, got %+v", c.NodeHealthStatuses())
	}
}
