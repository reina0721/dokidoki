//go:build postgres

package driver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type liveRecord struct {
	ID        string            `store:"_id,omitempty"`
	Tenant    string            `store:"tenant"`
	Email     string            `store:"email,omitempty"`
	Title     string            `store:"title"`
	Tags      []string          `store:"tags,omitempty"`
	Score     int64             `store:"score"`
	Budget    int64             `store:"budget"`
	Spent     int64             `store:"spent"`
	Deleted   bool              `store:"deleted"`
	Labels    map[string]string `store:"labels,omitempty"`
	CreatedAt time.Time         `store:"createdAt"`
	ExpiresAt *time.Time        `store:"expiresAt,omitempty"`
	RawBlob   []byte            `store:"rawBlob,omitempty"`
}

// TestLivePostgresConformance exercises the full Backend & Collection contract against a real
// PostgreSQL server when DOKIDOKI_TEST_POSTGRES_URI is configured.
func TestLivePostgresConformance(t *testing.T) {
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_POSTGRES_URI must be set when running -tags postgres")
	}

	ctx := context.Background()
	ep := storage.Endpoint{
		ID:          "pg-conformance",
		Driver:      "postgresql",
		Kind:        storage.KindRelational,
		Locality:    storage.LocalityNetworkShared,
		URI:         uri,
		MaxPoolSize: 16,
		Timeout:     "5s",
	}

	probe := Probe(ctx, ep)
	if !probe.Reachable {
		t.Fatalf("Probe failed on live PostgreSQL: %+v", probe)
	}

	rawBackend, err := Open(ctx, ep)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	b := rawBackend.(*Backend)
	t.Cleanup(func() {
		_ = b.Close(context.Background())
	})

	if err := b.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	suffix := datastore.NewID()[:12]
	colName := "conf_items_" + suffix
	ttlColName := "conf_ttl_" + suffix
	ownerA := "domains.conformance_a_" + suffix
	ownerB := "domains.conformance_b_" + suffix

	t.Cleanup(func() {
		cleanCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, n := range []string{colName, ttlColName} {
			if tbl, err := TableName(n); err == nil {
				_, _ = b.pool.Exec(cleanCtx, `DROP TABLE IF EXISTS `+QuoteIdent(tbl))
			}
			_, _ = b.pool.Exec(cleanCtx, `DELETE FROM "`+metaCollectionsTable+`" WHERE "name" = $1`, n)
		}
		_, _ = b.pool.Exec(cleanCtx, `DELETE FROM "`+metaSequencesTable+`" WHERE "owner" IN ($1, $2)`, ownerA, ownerB)
	})

	// 1. EnsureCollection with scalar, compound, partial unique, and GIN multikey indexes.
	err = b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: colName,
		Indexes: []datastore.IndexSpec{
			{
				Name:   "uniq_tenant_email",
				Keys:   []datastore.IndexKey{datastore.AscKey("tenant"), datastore.AscKey("email")},
				Unique: true,
				PartialFilter: datastore.And(
					datastore.Exists("email", true),
					datastore.Ne("email", ""),
					datastore.Eq("deleted", false),
				),
			},
			{
				Name: "score_desc",
				Keys: []datastore.IndexKey{datastore.DescKey("score"), datastore.AscKey("createdAt")},
			},
			{
				Name: "tags_gin",
				Keys: []datastore.IndexKey{datastore.MultikeyKey("tags")},
			},
		},
	})
	if err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	cols, err := b.ListCollections(ctx)
	if err != nil {
		t.Fatalf("ListCollections: %v", err)
	}
	foundCol := false
	for _, n := range cols {
		if n == colName {
			foundCol = true
			break
		}
	}
	if !foundCol {
		t.Fatalf("ListCollections missing %q: %v", colName, cols)
	}

	col := b.Collection(ownerA, colName)
	now := time.Now().UTC().Truncate(time.Microsecond)

	// 2. InsertOne, int64 precision, duplicate key, and partial unique behavior.
	r1 := liveRecord{
		ID:        "r1",
		Tenant:    "t1",
		Email:     "alice@example.com",
		Title:     "Alpha DokiDoki",
		Tags:      []string{"go", "postgres"},
		Score:     9007199254740993,
		Budget:    1000,
		Spent:     200,
		Labels:    map[string]string{"env": "prod"},
		CreatedAt: now,
		RawBlob:   []byte{0xca, 0xfe, 0xba, 0xbe},
	}
	if err := col.InsertOne(ctx, r1); err != nil {
		t.Fatalf("InsertOne r1: %v", err)
	}
	if err := col.InsertOne(ctx, liveRecord{ID: "r1", Tenant: "t1", Title: "Dup PK"}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey on duplicate _id, got %v", err)
	}
	if err := col.InsertOne(ctx, liveRecord{ID: "r2", Tenant: "t1", Email: "alice@example.com", Title: "Dup Email"}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("expected ErrDuplicateKey on partial unique index, got %v", err)
	}
	// Soft-deleted row with same email does not violate partial unique index (deleted=false).
	if err := col.InsertOne(ctx, liveRecord{ID: "r2", Tenant: "t1", Email: "alice@example.com", Deleted: true, Title: "Soft Deleted", CreatedAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("InsertOne deleted row should bypass partial unique index: %v", err)
	}

	// 3. InsertMany unordered continues past duplicate.
	err = col.InsertMany(ctx, []any{
		liveRecord{ID: "r3", Tenant: "t1", Email: "bob@example.com", Title: "Beta", Tags: []string{"go", "sql"}, Score: 50, Budget: 300, Spent: 250, CreatedAt: now.Add(2 * time.Second)},
		liveRecord{ID: "r1", Tenant: "t1", Title: "Dup"},
		liveRecord{ID: "r4", Tenant: "t2", Email: "carol@example.com", Title: "Gamma", Tags: []string{"rust"}, Score: 80, Budget: 100, Spent: 150, CreatedAt: now.Add(3 * time.Second)},
	}, false)
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("InsertMany unordered expected ErrDuplicateKey, got %v", err)
	}

	// 4. FindOne, Find, Count, FieldCmp, In(array), Projection, Sort, Skip, Limit.
	var fetched liveRecord
	if err := col.FindOne(ctx, datastore.Eq("_id", "r1"), datastore.FindOneOptions{}, &fetched); err != nil {
		t.Fatalf("FindOne r1: %v", err)
	}
	if fetched.Score != r1.Score || string(fetched.RawBlob) != string(r1.RawBlob) || !fetched.CreatedAt.Equal(now) {
		t.Fatalf("roundtrip fidelity mismatch: %+v", fetched)
	}

	var matched []liveRecord
	err = col.Find(ctx, datastore.And(
		datastore.In("tags", []string{"go"}),
		datastore.FieldCmp("spent", datastore.OpLt, "budget"),
	), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("title")},
	}, &matched)
	if err != nil {
		t.Fatalf("Find complex: %v", err)
	}
	if len(matched) != 2 || matched[0].ID != "r1" || matched[1].ID != "r3" {
		t.Fatalf("unexpected Find matches: %+v", matched)
	}

	cnt, err := col.Count(ctx, datastore.Eq("tenant", "t1"))
	if err != nil || cnt != 3 {
		t.Fatalf("Count(tenant=t1) = (%d, %v), want (3, nil)", cnt, err)
	}

	// 5. Atomic UpdateOne / UpdateMany / ReplaceOne / FindOneAndUpdate / FindOneAndReplace / FindOneAndDelete.
	ur, err := col.UpdateOne(ctx, datastore.Eq("_id", "r3"), datastore.NewMutation().Inc("spent", 25).AddToSet("tags", "go", "ha"), false)
	if err != nil || ur.Matched != 1 || ur.Modified != 1 {
		t.Fatalf("UpdateOne: %+v, err=%v", ur, err)
	}
	urUpsert, err := col.UpdateOne(ctx, datastore.Eq("_id", "r5"), datastore.NewMutation().Set("tenant", "t2").Set("title", "Upserted").SetOnInsert("score", int64(10)), true)
	if err != nil || urUpsert.Upserted != 1 {
		t.Fatalf("UpdateOne upsert: %+v, err=%v", urUpsert, err)
	}
	var updated liveRecord
	if err := col.FindOneAndUpdate(ctx, datastore.Eq("_id", "r5"), datastore.NewMutation().Inc("score", 5), datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &updated); err != nil {
		t.Fatalf("FindOneAndUpdate: %v", err)
	}
	if updated.Score != 15 {
		t.Fatalf("expected score=15, got %d", updated.Score)
	}

	um, err := col.UpdateMany(ctx, datastore.Eq("tenant", "t2"), datastore.NewMutation().Set("labels.tier", "gold"))
	if err != nil || um.Matched < 2 || um.Modified < 2 {
		t.Fatalf("UpdateMany: %+v, err=%v", um, err)
	}

	repRes, err := col.ReplaceOne(ctx, datastore.Eq("_id", "r5"), liveRecord{
		Tenant: "t2", Title: "Replaced", Score: 99, CreatedAt: now,
	}, false)
	if err != nil || repRes.Matched != 1 || repRes.Modified != 1 {
		t.Fatalf("ReplaceOne: %+v, err=%v", repRes, err)
	}

	var prevReplaced liveRecord
	if err := col.FindOneAndReplace(ctx, datastore.Eq("_id", "r5"), liveRecord{
		Tenant: "t2", Title: "ReplacedAgain", Score: 120, CreatedAt: now,
	}, datastore.FindOneAndUpdateOptions{ReturnAfter: false}, &prevReplaced); err != nil {
		t.Fatalf("FindOneAndReplace: %v", err)
	}
	if prevReplaced.Title != "Replaced" || prevReplaced.Score != 99 {
		t.Fatalf("FindOneAndReplace before doc mismatch: %+v", prevReplaced)
	}

	var deletedRec liveRecord
	if err := col.FindOneAndDelete(ctx, datastore.Eq("_id", "r5"), datastore.FindOneOptions{}, &deletedRec); err != nil {
		t.Fatalf("FindOneAndDelete: %v", err)
	}
	if deletedRec.Title != "ReplacedAgain" {
		t.Fatalf("FindOneAndDelete doc mismatch: %+v", deletedRec)
	}

	bulkRes, err := col.BulkWrite(ctx, []datastore.BulkOp{
		{Kind: datastore.BulkInsert, Doc: liveRecord{ID: "b1", Tenant: "bulk", Title: "B1", Score: 1, CreatedAt: now}},
		{Kind: datastore.BulkInsert, Doc: liveRecord{ID: "b2", Tenant: "bulk", Title: "B2", Score: 2, CreatedAt: now}},
		{Kind: datastore.BulkUpdateOne, Filter: datastore.Eq("_id", "b1"), Mutation: datastore.NewMutation().Inc("score", 9)},
		{Kind: datastore.BulkDeleteOne, Filter: datastore.Eq("_id", "b2")},
	}, true)
	if err != nil || bulkRes.Inserted != 2 || bulkRes.Modified != 1 || bulkRes.Deleted != 1 {
		t.Fatalf("BulkWrite: %+v, err=%v", bulkRes, err)
	}
	delN, err := col.DeleteMany(ctx, datastore.Eq("tenant", "bulk"))
	if err != nil || delN != 1 {
		t.Fatalf("DeleteMany(tenant=bulk) = (%d, %v), want (1, nil)", delN, err)
	}

	if err := b.UpsertRawBatch(ctx, colName, []datastore.RawDoc{
		{ID: "raw1", Doc: datastore.Document{"_id": "raw1", "tenant": "raw", "title": "RawUpserted", "score": int64(7)}},
	}); err != nil {
		t.Fatalf("UpsertRawBatch: %v", err)
	}
	delOne, err := col.DeleteOne(ctx, datastore.Eq("_id", "raw1"))
	if err != nil || delOne != 1 {
		t.Fatalf("DeleteOne(raw1) = (%d, %v), want (1, nil)", delOne, err)
	}

	// Concurrent atomic quota decrement proving FOR UPDATE linearizability.
	if err := col.InsertOne(ctx, liveRecord{ID: "quota", Tenant: "t1", Title: "Quota", Score: 10}); err != nil {
		t.Fatalf("InsertOne quota: %v", err)
	}
	var wg sync.WaitGroup
	var wins atomic.Int64
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var after liveRecord
			err := col.FindOneAndUpdate(
				ctx,
				datastore.And(datastore.Eq("_id", "quota"), datastore.Gt("score", 0)),
				datastore.NewMutation().Inc("score", -1),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&after,
			)
			if err == nil {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 10 {
		t.Fatalf("expected exactly 10 linearizable quota decrements, got %d", wins.Load())
	}

	// 6. WithinTx commit, rollback, nested savepoint, and cross-owner rejection.
	if err := b.WithinTx(ctx, ownerA, func(txCtx context.Context) error {
		// Foreign owner must be rejected immediately.
		if err := b.WithinTx(txCtx, ownerB, func(context.Context) error { return nil }); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("expected ErrCrossOwnerTransaction in nested WithinTx, got %v", err)
		}
		if err := b.Collection(ownerB, colName).InsertOne(txCtx, liveRecord{ID: "foreign"}); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			return fmt.Errorf("expected ErrCrossOwnerTransaction on foreign collection, got %v", err)
		}
		// Same owner write + inner savepoint rollback.
		if err := col.InsertOne(txCtx, liveRecord{ID: "tx_ok", Tenant: "tx", Title: "Committed"}); err != nil {
			return err
		}
		_ = b.WithinTx(txCtx, ownerA, func(spCtx context.Context) error {
			if err := col.InsertOne(spCtx, liveRecord{ID: "tx_sp_abort", Tenant: "tx", Title: "Aborted"}); err != nil {
				return err
			}
			return errors.New("rollback savepoint")
		})
		return nil
	}); err != nil {
		t.Fatalf("WithinTx: %v", err)
	}
	if err := col.FindOne(ctx, datastore.Eq("_id", "tx_ok"), datastore.FindOneOptions{}, &fetched); err != nil {
		t.Fatalf("expected tx_ok committed, got %v", err)
	}
	if err := col.FindOne(ctx, datastore.Eq("_id", "tx_sp_abort"), datastore.FindOneOptions{}, &fetched); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("expected tx_sp_abort rolled back, got %v", err)
	}

	// 7. Sequences: NextSequence & EnsureSequenceAtLeast.
	v1, err := b.NextSequence(ctx, ownerA, "invoice", 1)
	if err != nil || v1 != 1 {
		t.Fatalf("NextSequence #1 = (%d, %v), want (1, nil)", v1, err)
	}
	v2, err := b.EnsureSequenceAtLeast(ctx, ownerA, "invoice", 100)
	if err != nil || v2 != 100 {
		t.Fatalf("EnsureSequenceAtLeast(100) = (%d, %v), want (100, nil)", v2, err)
	}
	v3, err := b.EnsureSequenceAtLeast(ctx, ownerA, "invoice", 50)
	if err != nil || v3 != 100 {
		t.Fatalf("EnsureSequenceAtLeast(50) = (%d, %v), want (100, nil)", v3, err)
	}
	v4, err := b.NextSequence(ctx, ownerA, "invoice", 5)
	if err != nil || v4 != 105 {
		t.Fatalf("NextSequence(+5) = (%d, %v), want (105, nil)", v4, err)
	}

	// 8. AggregateGroup with UnwindPath.
	var aggRows []struct {
		Tag   string `store:"tags"`
		Count int64  `store:"count"`
	}
	if err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("tenant", "t1"),
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics:    []datastore.GroupMetric{{As: "count", Func: datastore.AggCount}},
		Sort:       []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	}, &aggRows); err != nil {
		t.Fatalf("AggregateGroup: %v", err)
	}
	if len(aggRows) == 0 || aggRows[0].Tag != "go" || aggRows[0].Count != 2 {
		t.Fatalf("unexpected AggregateGroup result: %+v", aggRows)
	}

	// 9. Inspect, ScanCollection, UpsertRawBatch, BulkWrite.
	stats, err := b.Inspect(ctx, colName)
	if err != nil || stats.Count == 0 || len(stats.Indexes) < 4 {
		t.Fatalf("unexpected Inspect stats: %+v, err=%v", stats, err)
	}
	var scanned int
	if err := b.ScanCollection(ctx, colName, 2, func(batch []datastore.RawDoc) error {
		scanned += len(batch)
		return nil
	}); err != nil || int64(scanned) != stats.Count {
		t.Fatalf("ScanCollection scanned=%d stats.Count=%d err=%v", scanned, stats.Count, err)
	}

	// 10. TTL filtering and opportunistic cleanup.
	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name:        ttlColName,
		RetentionAt: "expiresAt",
	}); err != nil {
		t.Fatalf("EnsureCollection TTL: %v", err)
	}
	ttlCol := b.Collection(ownerA, ttlColName)
	past := time.Now().UTC().Add(-time.Minute)
	future := time.Now().UTC().Add(time.Hour)
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "expired1", Title: "Gone", ExpiresAt: &past}); err != nil {
		t.Fatalf("InsertOne expired1: %v", err)
	}
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "alive1", Title: "Here", ExpiresAt: &future}); err != nil {
		t.Fatalf("InsertOne alive1: %v", err)
	}
	if liveCnt, err := ttlCol.Count(ctx, datastore.All()); err != nil || liveCnt != 1 {
		t.Fatalf("TTL Count = (%d, %v), want (1, nil)", liveCnt, err)
	}
	// Re-inserting expired1 triggers opportunistic purge and succeeds.
	if err := ttlCol.InsertOne(ctx, liveRecord{ID: "expired1", Title: "Reborn", ExpiresAt: &future}); err != nil {
		t.Fatalf("re-insert expired _id should succeed after opportunistic purge: %v", err)
	}
}
