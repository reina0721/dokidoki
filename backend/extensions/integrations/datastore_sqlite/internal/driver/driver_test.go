package driver_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/datastore_sqlite/internal/driver"
)

type nestedStats struct {
	Views int64 `store:"views"`
	Likes int64 `store:"likes"`
}

type itemEntry struct {
	SKU string `store:"sku"`
	Qty int64  `store:"qty"`
}

type testRecord struct {
	ID        string            `store:"_id,omitempty"`
	Title     string            `store:"title"`
	Email     string            `store:"email,omitempty"`
	Status    string            `store:"status,omitempty"`
	Deleted   bool              `store:"deleted"`
	Score     int64             `store:"score"`
	Budget    int64             `store:"budget"`
	Spent     int64             `store:"spent"`
	Tags      []string          `store:"tags,omitempty"`
	Stats     nestedStats       `store:"stats"`
	Items     []itemEntry       `store:"items,omitempty"`
	Meta      map[string]string `store:"meta,omitempty"`
	CreatedAt time.Time         `store:"createdAt,omitempty"`
}

func openTestFileBackend(t *testing.T) (datastore.Backend, storage.Endpoint) {
	t.Helper()
	ep := storage.Endpoint{
		ID:       "test-sqlite-file",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     filepath.Join(t.TempDir(), "sub", "store.db"),
	}
	b, err := driver.Open(t.Context(), ep)
	if err != nil {
		t.Fatalf("Open file backend: %v", err)
	}
	t.Cleanup(func() {
		if err := b.Close(context.Background()); err != nil {
			t.Errorf("Close backend: %v", err)
		}
	})
	return b, ep
}

func openTestMemoryBackend(t *testing.T) datastore.Backend {
	t.Helper()
	ep := storage.Endpoint{
		ID:       "test-sqlite-mem",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     ":memory:",
	}
	b, err := driver.Open(t.Context(), ep)
	if err != nil {
		t.Fatalf("Open memory backend: %v", err)
	}
	t.Cleanup(func() {
		if err := b.Close(context.Background()); err != nil {
			t.Errorf("Close memory backend: %v", err)
		}
	})
	return b
}

func TestCRUDNestedPathsAndExactInt64(t *testing.T) {
	for _, mode := range []string{"file", "memory"} {
		t.Run(mode, func(t *testing.T) {
			var b datastore.Backend
			if mode == "file" {
				b, _ = openTestFileBackend(t)
			} else {
				b = openTestMemoryBackend(t)
			}
			ctx := t.Context()
			if b.DriverName() != "sqlite" {
				t.Fatalf("DriverName = %q, want sqlite", b.DriverName())
			}

			col := b.Collection("domains.test", "records")
			if col.Name() != "records" {
				t.Fatalf("Name = %q, want records", col.Name())
			}

			baseTime := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
			laterTime := baseTime.Add(500 * time.Millisecond)

			in := testRecord{
				ID:     "rec-1",
				Title:  "Precision Check",
				Status: "active",
				Score:  9007199254740993, // 2^53 + 1
				Budget: math.MaxInt64,
				Spent:  100,
				Tags:   []string{"go", "sqlite"},
				Stats:  nestedStats{Views: 42, Likes: 7},
				Meta:   map[string]string{"content-type": "application/json"},
				CreatedAt: baseTime,
			}
			if err := col.InsertOne(ctx, in); err != nil {
				t.Fatalf("InsertOne: %v", err)
			}

			// Duplicate primary key must map to ErrDuplicateKey.
			if err := col.InsertOne(ctx, in); !errors.Is(err, datastore.ErrDuplicateKey) {
				t.Fatalf("duplicate InsertOne err = %v, want ErrDuplicateKey", err)
			}

			// Insert second doc with fractional timestamp after whole-second baseTime.
			if err := col.InsertOne(ctx, testRecord{
				ID:        "rec-2",
				Title:     "Second Item",
				Status:    "draft",
				Score:     10,
				Budget:    500,
				Spent:     600,
				Stats:     nestedStats{Views: 5, Likes: 1},
				CreatedAt: laterTime,
			}); err != nil {
				t.Fatalf("InsertOne second: %v", err)
			}

			// Verify exact int64 & nested path query + decode.
			var got testRecord
			err := col.FindOne(ctx, datastore.And(
				datastore.Eq("score", int64(9007199254740993)),
				datastore.Eq("stats.views", 42),
				datastore.Eq("meta.content-type", "application/json"),
			), datastore.FindOneOptions{}, &got)
			if err != nil {
				t.Fatalf("FindOne: %v", err)
			}
			if got.Score != 9007199254740993 || got.Budget != math.MaxInt64 {
				t.Fatalf("int64 precision lost: score=%d budget=%d", got.Score, got.Budget)
			}
			if got.Stats.Views != 42 || got.Meta["content-type"] != "application/json" {
				t.Fatalf("nested fields mismatch: %+v", got)
			}

			// Timestamp comparison across whole-second ("Z") vs fractional-second (".5Z").
			var afterBase []testRecord
			if err := col.Find(ctx, datastore.Gt("createdAt", baseTime), datastore.FindOptions{}, &afterBase); err != nil {
				t.Fatalf("Find Gt time: %v", err)
			}
			if len(afterBase) != 1 || afterBase[0].ID != "rec-2" {
				t.Fatalf("Find Gt time got %+v, want only rec-2", afterBase)
			}

			// Sort, Skip, Limit, Projection.
			var paged []testRecord
			if err := col.Find(ctx, datastore.All(), datastore.FindOptions{
				Sort:       []datastore.SortField{datastore.Asc("stats.views")},
				Skip:       1,
				Limit:      1,
				Projection: []string{"title", "stats.views"},
			}, &paged); err != nil {
				t.Fatalf("Find paged: %v", err)
			}
			if len(paged) != 1 || paged[0].ID != "rec-1" || paged[0].Title != "Precision Check" || paged[0].Status != "" {
				t.Fatalf("unexpected paged/projected doc: %+v", paged)
			}

			// UpdateOne & UpdateMany.
			ures, err := col.UpdateOne(ctx, datastore.Eq("_id", "rec-1"), datastore.NewMutation().
				Inc("stats.views", 8).
				Set("status", "published"), false)
			if err != nil || ures.Matched != 1 || ures.Modified != 1 {
				t.Fatalf("UpdateOne: res=%+v err=%v", ures, err)
			}

			// Idempotent update (no change) reports Matched=1, Modified=0.
			ures, err = col.UpdateOne(ctx, datastore.Eq("_id", "rec-1"), datastore.NewMutation().Set("status", "published"), false)
			if err != nil || ures.Matched != 1 || ures.Modified != 0 {
				t.Fatalf("noop UpdateOne: res=%+v err=%v", ures, err)
			}

			// UpdateOne upsert.
			ures, err = col.UpdateOne(ctx, datastore.Eq("_id", "rec-3"), datastore.NewMutation().
				Set("title", "Upserted").
				SetOnInsert("status", "new"), true)
			if err != nil || ures.Upserted != 1 {
				t.Fatalf("upsert UpdateOne: res=%+v err=%v", ures, err)
			}

			// UpdateMany.
			mres, err := col.UpdateMany(ctx, datastore.In("_id", []string{"rec-1", "rec-2"}), datastore.NewMutation().Inc("spent", 10))
			if err != nil || mres.Matched != 2 || mres.Modified != 2 {
				t.Fatalf("UpdateMany: res=%+v err=%v", mres, err)
			}

			// ReplaceOne (existing + upsert).
			rres, err := col.ReplaceOne(ctx, datastore.Eq("_id", "rec-3"), testRecord{Title: "Replaced", Status: "done"}, false)
			if err != nil || rres.Matched != 1 || rres.Modified != 1 {
				t.Fatalf("ReplaceOne: res=%+v err=%v", rres, err)
			}
			var replaced testRecord
			if err := col.FindOne(ctx, datastore.Eq("_id", "rec-3"), datastore.FindOneOptions{}, &replaced); err != nil {
				t.Fatalf("FindOne replaced: %v", err)
			}
			if replaced.ID != "rec-3" || replaced.Title != "Replaced" || replaced.Status != "done" {
				t.Fatalf("replaced mismatch: %+v", replaced)
			}

			// FindOneAndReplace (ReturnAfter=false returns prior state).
			var prev testRecord
			err = col.FindOneAndReplace(ctx, datastore.Eq("_id", "rec-3"), testRecord{Title: "ReplacedAgain"}, datastore.FindOneAndUpdateOptions{ReturnAfter: false}, &prev)
			if err != nil || prev.Title != "Replaced" {
				t.Fatalf("FindOneAndReplace: prev=%+v err=%v", prev, err)
			}

			// FindOneAndDelete.
			var deleted testRecord
			err = col.FindOneAndDelete(ctx, datastore.Eq("_id", "rec-3"), datastore.FindOneOptions{}, &deleted)
			if err != nil || deleted.Title != "ReplacedAgain" {
				t.Fatalf("FindOneAndDelete: deleted=%+v err=%v", deleted, err)
			}
			if err := col.FindOne(ctx, datastore.Eq("_id", "rec-3"), datastore.FindOneOptions{}, &deleted); !errors.Is(err, datastore.ErrNotFound) {
				t.Fatalf("expected ErrNotFound after delete, got %v", err)
			}

			// Count, DeleteOne, DeleteMany.
			cnt, err := col.Count(ctx, datastore.All())
			if err != nil || cnt != 2 {
				t.Fatalf("Count = %d, err = %v, want 2", cnt, err)
			}
			nDel, err := col.DeleteOne(ctx, datastore.Eq("_id", "rec-2"))
			if err != nil || nDel != 1 {
				t.Fatalf("DeleteOne = %d, err = %v", nDel, err)
			}
			nDel, err = col.DeleteMany(ctx, datastore.All())
			if err != nil || nDel != 1 {
				t.Fatalf("DeleteMany = %d, err = %v", nDel, err)
			}
		})
	}
}

func TestInsertManyAndBulkWrite(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()
	col := b.Collection("domains.test", "batch_items")

	// Unordered InsertMany skips duplicates and inserts valid documents.
	err := col.InsertMany(ctx, []any{
		datastore.Document{"_id": "a", "v": int64(1)},
		datastore.Document{"_id": "a", "v": int64(2)},
		datastore.Document{"_id": "b", "v": int64(3)},
	}, false)
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("unordered InsertMany err = %v, want ErrDuplicateKey", err)
	}
	cnt, err := col.Count(ctx, datastore.All())
	if err != nil || cnt != 2 {
		t.Fatalf("unordered InsertMany count = %d (err=%v), want 2", cnt, err)
	}

	// Ordered InsertMany stops at first duplicate.
	err = col.InsertMany(ctx, []any{
		datastore.Document{"_id": "c", "v": int64(4)},
		datastore.Document{"_id": "a", "v": int64(5)},
		datastore.Document{"_id": "d", "v": int64(6)},
	}, true)
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("ordered InsertMany err = %v, want ErrDuplicateKey", err)
	}
	if err := col.FindOne(ctx, datastore.Eq("_id", "d"), datastore.FindOneOptions{}, nil); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("ordered InsertMany should not have inserted d: err=%v", err)
	}

	// BulkWrite combining insert, update, upsert, replace, delete.
	bres, err := col.BulkWrite(ctx, []datastore.BulkOp{
		{Kind: datastore.BulkInsert, Doc: datastore.Document{"_id": "e", "v": int64(10)}},
		{Kind: datastore.BulkUpdateOne, Filter: datastore.Eq("_id", "e"), Mutation: datastore.NewMutation().Inc("v", 5)},
		{Kind: datastore.BulkUpdateOne, Filter: datastore.Eq("_id", "f"), Mutation: datastore.NewMutation().Set("v", int64(20)), Upsert: true},
		{Kind: datastore.BulkReplaceOne, Filter: datastore.Eq("_id", "b"), Doc: datastore.Document{"v": int64(30)}},
		{Kind: datastore.BulkDeleteOne, Filter: datastore.Eq("_id", "c")},
	}, true)
	if err != nil {
		t.Fatalf("BulkWrite: %v", err)
	}
	if bres.Inserted != 1 || bres.Matched != 2 || bres.Modified != 2 || bres.Upserted != 1 || bres.Deleted != 1 {
		t.Fatalf("unexpected BulkResult: %+v", bres)
	}
}

func TestUniqueAndPartialUniqueIndexesAndInspect(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "users",
		Indexes: []datastore.IndexSpec{
			{
				Name:   "uniq_handle",
				Keys:   []datastore.IndexKey{datastore.AscKey("handle")},
				Unique: true,
			},
			{
				Name:   "uniq_active_email",
				Keys:   []datastore.IndexKey{datastore.AscKey("email")},
				Unique: true,
				PartialFilter: datastore.And(
					datastore.Eq("deleted", false),
					datastore.Exists("email", true),
					datastore.Ne("email", ""),
				),
			},
			{
				Name: "idx_score_desc",
				Keys: []datastore.IndexKey{datastore.DescKey("score"), datastore.AscKey("handle")},
			},
		},
	})
	if err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}
	// Idempotent second EnsureCollection call.
	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "users",
		Indexes: []datastore.IndexSpec{
			{Name: "uniq_handle", Keys: []datastore.IndexKey{datastore.AscKey("handle")}, Unique: true},
		},
	}); err != nil {
		t.Fatalf("idempotent EnsureCollection: %v", err)
	}

	col := b.Collection("domains.accounts", "users")

	// Unique index enforcement.
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u1", "handle": "alice", "email": "alice@example.com", "deleted": false, "score": int64(10)}); err != nil {
		t.Fatalf("InsertOne u1: %v", err)
	}
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u2", "handle": "alice", "email": "other@example.com", "deleted": false}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("duplicate handle err = %v, want ErrDuplicateKey", err)
	}

	// Partial unique index rejects duplicate active email.
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u3", "handle": "alice2", "email": "alice@example.com", "deleted": false}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("duplicate active email err = %v, want ErrDuplicateKey", err)
	}

	// Partial unique index permits duplicate email when deleted=true, or empty email.
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u4", "handle": "old-alice", "email": "alice@example.com", "deleted": true}); err != nil {
		t.Fatalf("deleted user with same email should succeed: %v", err)
	}
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u5", "handle": "no-email-1", "email": "", "deleted": false}); err != nil {
		t.Fatalf("empty email #1 should succeed: %v", err)
	}
	if err := col.InsertOne(ctx, datastore.Document{"_id": "u6", "handle": "no-email-2", "email": "", "deleted": false}); err != nil {
		t.Fatalf("empty email #2 should succeed: %v", err)
	}

	// Inspect reports accurate count and index descriptors.
	stats, err := b.Inspect(ctx, "users")
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if stats.Name != "users" || stats.Count != 4 {
		t.Fatalf("Inspect stats = %+v, want count 4", stats)
	}
	if len(stats.Indexes) != 3 {
		t.Fatalf("Inspect indexes = %+v, want 3", stats.Indexes)
	}
	idxByName := map[string]datastore.IndexInfo{}
	for _, info := range stats.Indexes {
		idxByName[info.Name] = info
	}
	if !idxByName["uniq_handle"].Unique || !idxByName["uniq_active_email"].Unique || idxByName["idx_score_desc"].Unique {
		t.Fatalf("unexpected index unique flags: %+v", idxByName)
	}

	cols, err := b.ListCollections(ctx)
	if err != nil || !slices.Contains(cols, "users") {
		t.Fatalf("ListCollections = %v, err = %v", cols, err)
	}
}

func TestArrayInElemMatchAndFieldCmp(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()
	col := b.Collection("domains.catalog", "orders")

	docs := []any{
		testRecord{
			ID:     "o1",
			Title:  "Alpha Pack",
			Budget: 500,
			Spent:  200,
			Tags:   []string{"anime", "manga"},
			Items:  []itemEntry{{SKU: "A1", Qty: 3}, {SKU: "B2", Qty: 1}},
		},
		testRecord{
			ID:     "o2",
			Title:  "Beta Pack",
			Budget: 300,
			Spent:  400,
			Tags:   []string{"music", "art"},
			Items:  []itemEntry{{SKU: "A1", Qty: 1}, {SKU: "C3", Qty: 10}},
		},
		testRecord{
			ID:     "o3",
			Title:  "Gamma Pack",
			Budget: 1000,
			Spent:  100,
			Tags:   []string{"manga", "photo"},
			Items:  []itemEntry{{SKU: "B2", Qty: 5}},
		},
	}
	if err := col.InsertMany(ctx, docs, true); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	// Array $in + scalar Eq on array field must NOT be dropped by SQLite pushdown.
	var mangaDocs []testRecord
	if err := col.Find(ctx, datastore.In("tags", []string{"manga", "nonexistent"}), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("_id")},
	}, &mangaDocs); err != nil {
		t.Fatalf("Find In array: %v", err)
	}
	if len(mangaDocs) != 2 || mangaDocs[0].ID != "o1" || mangaDocs[1].ID != "o3" {
		t.Fatalf("Find In array got %+v, want [o1 o3]", mangaDocs)
	}

	var eqTagDocs []testRecord
	if err := col.Find(ctx, datastore.Eq("tags", "music"), datastore.FindOptions{}, &eqTagDocs); err != nil {
		t.Fatalf("Find Eq array: %v", err)
	}
	if len(eqTagDocs) != 1 || eqTagDocs[0].ID != "o2" {
		t.Fatalf("Find Eq array got %+v, want [o2]", eqTagDocs)
	}

	// Nested array-of-subdocs path Eq must NOT be dropped by SQLite pushdown.
	var skuDocs []testRecord
	if err := col.Find(ctx, datastore.Eq("items.sku", "B2"), datastore.FindOptions{
		Sort: []datastore.SortField{datastore.Asc("_id")},
	}, &skuDocs); err != nil {
		t.Fatalf("Find nested array path: %v", err)
	}
	if len(skuDocs) != 2 || skuDocs[0].ID != "o1" || skuDocs[1].ID != "o3" {
		t.Fatalf("Find nested array path got %+v, want [o1 o3]", skuDocs)
	}

	// ElemMatch + FieldCmp combined.
	var matched []testRecord
	err := col.Find(ctx, datastore.And(
		datastore.ElemMatch("items", datastore.And(
			datastore.Eq("sku", "A1"),
			datastore.Gte("qty", 2),
		)),
		datastore.FieldCmp("spent", datastore.OpLt, "budget"),
	), datastore.FindOptions{}, &matched)
	if err != nil {
		t.Fatalf("Find ElemMatch+FieldCmp: %v", err)
	}
	if len(matched) != 1 || matched[0].ID != "o1" {
		t.Fatalf("ElemMatch+FieldCmp got %+v, want [o1]", matched)
	}
}

func TestFindOneAndUpdateUpsertAndConcurrentCASRace(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "counters",
		Indexes: []datastore.IndexSpec{
			{Name: "uniq_key", Keys: []datastore.IndexKey{datastore.AscKey("key")}, Unique: true},
		},
	}); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	col := b.Collection("domains.race", "counters")

	// Upsert via FindOneAndUpdate seeds filter predicates and runs SetOnInsert.
	var created datastore.Document
	err := col.FindOneAndUpdate(
		ctx,
		datastore.Eq("key", "ticket-pool"),
		datastore.NewMutation().SetOnInsert("origin", "seed").Inc("hits", 1).Set("remaining", int64(5)),
		datastore.FindOneAndUpdateOptions{Upsert: true, ReturnAfter: true},
		&created,
	)
	if err != nil {
		t.Fatalf("FindOneAndUpdate upsert: %v", err)
	}
	if created["key"] != "ticket-pool" || created["origin"] != "seed" || created["hits"] != int64(1) {
		t.Fatalf("unexpected upserted doc: %+v", created)
	}

	// 20 concurrent goroutines race both unconditional increments and conditional CAS claims.
	const workers = 20
	var wg sync.WaitGroup
	var errCount atomic.Int64
	var claimed atomic.Int64
	errCh := make(chan error, workers*2)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var out datastore.Document
			if err := col.FindOneAndUpdate(
				ctx,
				datastore.Eq("key", "ticket-pool"),
				datastore.NewMutation().Inc("hits", 1),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&out,
			); err != nil {
				errCount.Add(1)
				errCh <- fmt.Errorf("inc race: %w", err)
				return
			}

			// Conditional CAS claim: decrement remaining only if remaining > 0.
			err := col.FindOneAndUpdate(
				ctx,
				datastore.And(datastore.Eq("key", "ticket-pool"), datastore.Gt("remaining", 0)),
				datastore.NewMutation().Inc("remaining", -1),
				datastore.FindOneAndUpdateOptions{ReturnAfter: true},
				&out,
			)
			if err == nil {
				claimed.Add(1)
			} else if !errors.Is(err, datastore.ErrNotFound) {
				errCount.Add(1)
				errCh <- fmt.Errorf("cas race: %w", err)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Error(e)
	}
	if errCount.Load() != 0 {
		t.Fatalf("concurrent race had %d unexpected errors", errCount.Load())
	}
	if claimed.Load() != 5 {
		t.Fatalf("CAS claimed = %d, want exactly 5", claimed.Load())
	}

	var final datastore.Document
	if err := col.FindOne(ctx, datastore.Eq("key", "ticket-pool"), datastore.FindOneOptions{}, &final); err != nil {
		t.Fatalf("FindOne final: %v", err)
	}
	if final["hits"] != int64(1+workers) {
		t.Fatalf("final hits = %v, want %d", final["hits"], 1+workers)
	}
	if final["remaining"] != int64(0) {
		t.Fatalf("final remaining = %v, want 0", final["remaining"])
	}
}

func TestAggregateGroupWithUnwind(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()
	col := b.Collection("domains.analytics", "posts")

	if err := col.InsertMany(ctx, []any{
		datastore.Document{"_id": "p1", "status": "live", "tags": []any{"go", "sqlite"}, "views": int64(100)},
		datastore.Document{"_id": "p2", "status": "live", "tags": []any{"go", "postgres"}, "views": int64(200)},
		datastore.Document{"_id": "p3", "status": "draft", "tags": []any{"go"}, "views": int64(999)},
	}, true); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	type tagRollup struct {
		Tag        string  `store:"tags"`
		Count      int64   `store:"count"`
		TotalViews int64   `store:"totalViews"`
		AvgViews   float64 `store:"avgViews"`
	}
	var rows []tagRollup
	err := col.AggregateGroup(ctx, datastore.GroupQuery{
		Match:      datastore.Eq("status", "live"),
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "totalViews", Func: datastore.AggSum, Field: "views"},
			{As: "avgViews", Func: datastore.AggAvg, Field: "views"},
		},
		Having: datastore.Gte("totalViews", 100),
		Sort:   []datastore.SortField{datastore.Desc("count"), datastore.Asc("tags")},
	}, &rows)
	if err != nil {
		t.Fatalf("AggregateGroup: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows (%+v), want 3", len(rows), rows)
	}
	if rows[0].Tag != "go" || rows[0].Count != 2 || rows[0].TotalViews != 300 || rows[0].AvgViews != 150 {
		t.Fatalf("unexpected top rollup row: %+v", rows[0])
	}
	if rows[1].Tag != "postgres" || rows[2].Tag != "sqlite" {
		t.Fatalf("unexpected secondary sort order: %+v", rows)
	}
}

func TestWithinTxCommitRollbackNestingAndCrossOwnerIsolation(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	colA := b.Collection("domains.alpha", "ledger")
	colB := b.Collection("domains.beta", "ledger")

	// Commit + same-owner nested WithinTx.
	err := b.WithinTx(ctx, "domains.alpha", func(txCtx context.Context) error {
		if err := colA.InsertOne(txCtx, datastore.Document{"_id": "t1", "amt": int64(10)}); err != nil {
			return err
		}
		return b.WithinTx(txCtx, "domains.alpha", func(innerCtx context.Context) error {
			return colA.InsertOne(innerCtx, datastore.Document{"_id": "t2", "amt": int64(20)})
		})
	})
	if err != nil {
		t.Fatalf("WithinTx commit: %v", err)
	}
	cnt, err := colA.Count(ctx, datastore.All())
	if err != nil || cnt != 2 {
		t.Fatalf("count after commit = %d (err=%v), want 2", cnt, err)
	}

	// Rollback discards both writes and auto-created tables.
	rollbackSentinel := errors.New("abort tx")
	err = b.WithinTx(ctx, "domains.alpha", func(txCtx context.Context) error {
		if err := colA.InsertOne(txCtx, datastore.Document{"_id": "t3", "amt": int64(30)}); err != nil {
			return err
		}
		ephemeral := b.Collection("domains.alpha", "rolled_back_col")
		if err := ephemeral.InsertOne(txCtx, datastore.Document{"_id": "e1"}); err != nil {
			return err
		}
		return rollbackSentinel
	})
	if !errors.Is(err, rollbackSentinel) {
		t.Fatalf("WithinTx rollback err = %v, want sentinel", err)
	}
	cnt, err = colA.Count(ctx, datastore.All())
	if err != nil || cnt != 2 {
		t.Fatalf("count after rollback = %d (err=%v), want 2", cnt, err)
	}
	// Inserting into rolled_back_col after rollback must still auto-create cleanly.
	if err := b.Collection("domains.alpha", "rolled_back_col").InsertOne(ctx, datastore.Document{"_id": "e2"}); err != nil {
		t.Fatalf("insert after rolled-back DDL failed: %v", err)
	}

	// Cross-owner isolation: alpha tx forbids beta WithinTx, writes, reads, and sequences.
	err = b.WithinTx(ctx, "domains.alpha", func(txCtx context.Context) error {
		if err := b.WithinTx(txCtx, "domains.beta", func(context.Context) error { return nil }); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner WithinTx err = %v, want ErrCrossOwnerTransaction", err)
		}
		if err := colB.InsertOne(txCtx, datastore.Document{"_id": "x"}); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner InsertOne err = %v, want ErrCrossOwnerTransaction", err)
		}
		if _, err := colB.Count(txCtx, datastore.All()); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner Count err = %v, want ErrCrossOwnerTransaction", err)
		}
		if _, err := b.NextSequence(txCtx, "domains.beta", "seq", 1); !errors.Is(err, transaction.ErrCrossOwnerTransaction) {
			t.Errorf("cross-owner NextSequence err = %v, want ErrCrossOwnerTransaction", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("outer WithinTx: %v", err)
	}
}

func TestSequencesAtomicAndConcurrent(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	v1, err := b.NextSequence(ctx, "domains.videos", "vid", 1)
	if err != nil || v1 != 1 {
		t.Fatalf("NextSequence #1 = %d, err = %v", v1, err)
	}
	v2, err := b.NextSequence(ctx, "domains.videos", "vid", 4)
	if err != nil || v2 != 5 {
		t.Fatalf("NextSequence #2 = %d, err = %v, want 5", v2, err)
	}
	floor, err := b.EnsureSequenceAtLeast(ctx, "domains.videos", "vid", 100)
	if err != nil || floor != 100 {
		t.Fatalf("EnsureSequenceAtLeast(100) = %d, err = %v", floor, err)
	}
	floor, err = b.EnsureSequenceAtLeast(ctx, "domains.videos", "vid", 50)
	if err != nil || floor != 100 {
		t.Fatalf("EnsureSequenceAtLeast(50) = %d, err = %v, want 100", floor, err)
	}

	// Owner isolation on identical seq_key.
	other, err := b.NextSequence(ctx, "domains.accounts", "vid", 1)
	if err != nil || other != 1 {
		t.Fatalf("isolated owner NextSequence = %d, err = %v, want 1", other, err)
	}

	// Concurrent allocation produces strictly unique values 101..120.
	const n = 20
	results := make([]int64, n)
	var wg sync.WaitGroup
	var fail atomic.Bool
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			val, err := b.NextSequence(ctx, "domains.videos", "vid", 1)
			if err != nil {
				fail.Store(true)
				t.Errorf("concurrent NextSequence: %v", err)
				return
			}
			results[idx] = val
		}(i)
	}
	wg.Wait()
	if fail.Load() {
		t.Fatal("concurrent sequence errors occurred")
	}
	slices.Sort(results)
	for i, v := range results {
		want := int64(101 + i)
		if v != want {
			t.Fatalf("sorted seq[%d] = %d, want %d (all=%v)", i, v, want, results)
		}
	}
}

func TestTTLExpiryAndReinsertAfterPurge(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "sessions",
		Indexes: []datastore.IndexSpec{
			{
				Name:   "uniq_token",
				Keys:   []datastore.IndexKey{datastore.AscKey("token")},
				Unique: true,
			},
			{
				Name:        "ttl_created",
				Keys:        []datastore.IndexKey{datastore.AscKey("createdAt")},
				ExpireAfter: 50 * time.Millisecond,
			},
		},
	})
	if err != nil {
		t.Fatalf("EnsureCollection TTL: %v", err)
	}

	col := b.Collection("domains.sessions", "sessions")
	now := time.Now().UTC()

	// Already expired doc (created 5s ago, TTL 50ms) and live doc (created 5s in future).
	if err := col.InsertOne(ctx, datastore.Document{
		"_id":       "s-expired",
		"token":     "tok-reusable",
		"createdAt": now.Add(-5 * time.Second),
	}); err != nil {
		t.Fatalf("InsertOne expired: %v", err)
	}
	if err := col.InsertOne(ctx, datastore.Document{
		"_id":       "s-live",
		"token":     "tok-live",
		"createdAt": now.Add(10 * time.Second),
	}); err != nil {
		t.Fatalf("InsertOne live: %v", err)
	}

	// Expired row is invisible to FindOne, Find, Count, and Inspect.
	if err := col.FindOne(ctx, datastore.Eq("_id", "s-expired"), datastore.FindOneOptions{}, nil); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("expired FindOne err = %v, want ErrNotFound", err)
	}
	cnt, err := col.Count(ctx, datastore.All())
	if err != nil || cnt != 1 {
		t.Fatalf("Count = %d (err=%v), want 1", cnt, err)
	}
	stats, err := b.Inspect(ctx, "sessions")
	if err != nil || stats.Count != 1 {
		t.Fatalf("Inspect count = %d (err=%v), want 1", stats.Count, err)
	}

	// Re-inserting with the expired row's unique token succeeds after opportunistic purge.
	if err := col.InsertOne(ctx, datastore.Document{
		"_id":       "s-reissued",
		"token":     "tok-reusable",
		"createdAt": now.Add(10 * time.Second),
	}); err != nil {
		t.Fatalf("re-insert after TTL expiry failed: %v", err)
	}
	cnt, err = col.Count(ctx, datastore.All())
	if err != nil || cnt != 2 {
		t.Fatalf("Count after reissue = %d (err=%v), want 2", cnt, err)
	}
}

func TestScanCollectionUpsertRawBatchAndReopenPersistence(t *testing.T) {
	b, ep := openTestFileBackend(t)
	ctx := t.Context()

	future := time.Now().UTC().Add(1 * time.Hour).Truncate(time.Millisecond)
	past := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Millisecond)

	batch := []datastore.RawDoc{
		{ID: "raw-1", Doc: datastore.Document{"_id": "raw-1", "name": "one", "n": int64(9007199254740993)}, ExpiresAt: &future},
		{ID: "raw-2", Doc: datastore.Document{"_id": "raw-2", "name": "two", "n": int64(2)}},
		{ID: "raw-3", Doc: datastore.Document{"_id": "raw-3", "name": "three", "n": int64(3)}},
		{ID: "raw-expired", Doc: datastore.Document{"_id": "raw-expired", "name": "gone"}, ExpiresAt: &past},
	}
	if err := b.UpsertRawBatch(ctx, "migration_col", batch); err != nil {
		t.Fatalf("UpsertRawBatch: %v", err)
	}
	// Overwrite raw-2 via UpsertRawBatch.
	if err := b.UpsertRawBatch(ctx, "migration_col", []datastore.RawDoc{
		{ID: "raw-2", Doc: datastore.Document{"_id": "raw-2", "name": "two-updated", "n": int64(22)}},
	}); err != nil {
		t.Fatalf("UpsertRawBatch overwrite: %v", err)
	}

	var scanned []datastore.RawDoc
	batches := 0
	err := b.ScanCollection(ctx, "migration_col", 2, func(b []datastore.RawDoc) error {
		batches++
		scanned = append(scanned, b...)
		return nil
	})
	if err != nil {
		t.Fatalf("ScanCollection: %v", err)
	}
	if batches != 2 || len(scanned) != 3 {
		t.Fatalf("ScanCollection batches=%d len=%d, want 2 batches / 3 active docs", batches, len(scanned))
	}
	if scanned[0].ID != "raw-1" || scanned[0].Doc["n"] != int64(9007199254740993) || scanned[0].ExpiresAt == nil || !scanned[0].ExpiresAt.Equal(future) {
		t.Fatalf("unexpected scanned[0]: %+v", scanned[0])
	}
	if scanned[1].ID != "raw-2" || scanned[1].Doc["name"] != "two-updated" {
		t.Fatalf("unexpected scanned[1]: %+v", scanned[1])
	}

	// Close and reopen the same SQLite file to verify metadata & data persistence.
	if err := b.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := b.Ping(ctx); !errors.Is(err, datastore.ErrUnavailable) {
		t.Fatalf("Ping after Close = %v, want ErrUnavailable", err)
	}

	reopened, err := driver.Open(ctx, ep)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close(context.Background()) }()

	var got datastore.Document
	if err := reopened.Collection("domains.mig", "migration_col").FindOne(ctx, datastore.Eq("_id", "raw-1"), datastore.FindOneOptions{}, &got); err != nil {
		t.Fatalf("FindOne after reopen: %v", err)
	}
	if got["n"] != int64(9007199254740993) {
		t.Fatalf("reopened int64 mismatch: %v", got["n"])
	}
}

func TestProbeReachableAndFailureCases(t *testing.T) {
	ctx := t.Context()

	// File DB probe.
	filePath := filepath.Join(t.TempDir(), "probe_dir", "probe.db")
	res := driver.Probe(ctx, storage.Endpoint{
		ID:       "sqlite-file",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     filePath,
		Timeout:  "5s",
	})
	if !res.Reachable || res.Error != "" || res.Driver != "sqlite" || res.Details["sqliteVersion"] == "" {
		t.Fatalf("file Probe failed: %+v", res)
	}

	// Memory DB probe.
	memRes := driver.Probe(ctx, storage.Endpoint{
		ID:       "sqlite-mem",
		Driver:   "sqlite3",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     ":memory:",
	})
	if !memRes.Reachable || memRes.Error != "" {
		t.Fatalf("memory Probe failed: %+v", memRes)
	}

	// Empty path probe fails cleanly.
	emptyRes := driver.Probe(ctx, storage.Endpoint{ID: "bad-empty", Driver: "sqlite"})
	if emptyRes.Reachable || emptyRes.Error == "" {
		t.Fatalf("expected empty path Probe failure, got %+v", emptyRes)
	}

	// Unwritable path (parent is a regular file) fails cleanly.
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badRes := driver.Probe(ctx, storage.Endpoint{
		ID:     "bad-path",
		Driver: "sqlite",
		Path:   filepath.Join(blocker, "nested", "db.sqlite"),
	})
	if badRes.Reachable || badRes.Error == "" {
		t.Fatalf("expected unwritable path Probe failure, got %+v", badRes)
	}
}

func TestConcurrentWALReadersAndWritersAndDuplicateOnUpdate(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "accounts",
		Indexes: []datastore.IndexSpec{
			{Name: "uniq_email", Keys: []datastore.IndexKey{datastore.AscKey("email")}, Unique: true},
		},
	}); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}

	col := b.Collection("domains.accounts", "accounts")
	if err := col.InsertMany(ctx, []any{
		datastore.Document{"_id": "a1", "email": "one@example.com", "hits": int64(0)},
		datastore.Document{"_id": "a2", "email": "two@example.com", "hits": int64(0)},
	}, true); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	// Updating a2 to collide with a1's unique email must return ErrDuplicateKey without modifying a2.
	err := col.FindOneAndUpdate(ctx, datastore.Eq("_id", "a2"), datastore.NewMutation().Set("email", "one@example.com"), datastore.FindOneAndUpdateOptions{ReturnAfter: true}, nil)
	if !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("FindOneAndUpdate duplicate err = %v, want ErrDuplicateKey", err)
	}
	var a2 datastore.Document
	if err := col.FindOne(ctx, datastore.Eq("_id", "a2"), datastore.FindOneOptions{}, &a2); err != nil {
		t.Fatalf("FindOne a2: %v", err)
	}
	if a2["email"] != "two@example.com" {
		t.Fatalf("a2 email corrupted: %v", a2["email"])
	}

	// Hammer WAL DB with 10 concurrent readers and 20 concurrent writers simultaneously.
	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if err := col.FindOneAndUpdate(ctx, datastore.Eq("_id", "a1"), datastore.NewMutation().Inc("hits", 1), datastore.FindOneAndUpdateOptions{}, nil); err != nil {
				errCh <- fmt.Errorf("writer %d update: %w", n, err)
			}
			if err := col.InsertOne(ctx, datastore.Document{"_id": fmt.Sprintf("w-%d", n), "email": fmt.Sprintf("w-%d@example.com", n), "hits": int64(n)}); err != nil {
				errCh <- fmt.Errorf("writer %d insert: %w", n, err)
			}
		}(i)
	}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				if _, err := col.Count(ctx, datastore.Gte("hits", 0)); err != nil {
					errCh <- fmt.Errorf("reader %d count: %w", n, err)
					return
				}
				var docs []datastore.Document
				if err := col.Find(ctx, datastore.All(), datastore.FindOptions{Limit: 5}, &docs); err != nil {
					errCh <- fmt.Errorf("reader %d find: %w", n, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}

	var a1 datastore.Document
	if err := col.FindOne(ctx, datastore.Eq("_id", "a1"), datastore.FindOneOptions{}, &a1); err != nil {
		t.Fatalf("FindOne a1: %v", err)
	}
	if a1["hits"] != int64(20) {
		t.Fatalf("a1 hits = %v, want 20", a1["hits"])
	}
}

func TestCollectionNameIsolationRetentionAtCustomPKAndRichFilters(t *testing.T) {
	b, _ := openTestFileBackend(t)
	ctx := t.Context()

	// Hyphen/dot vs underscore collection names must map to distinct tables.
	colDash := b.Collection("domains.misc", "audit-events.v1")
	colUnder := b.Collection("domains.misc", "audit_events_v1")
	if err := colDash.InsertOne(ctx, datastore.Document{"_id": "1", "src": "dash"}); err != nil {
		t.Fatalf("InsertOne dash: %v", err)
	}
	if err := colUnder.InsertOne(ctx, datastore.Document{"_id": "1", "src": "under"}); err != nil {
		t.Fatalf("InsertOne under: %v", err)
	}
	var d1, d2 datastore.Document
	if err := colDash.FindOne(ctx, datastore.Eq("_id", "1"), datastore.FindOneOptions{}, &d1); err != nil || d1["src"] != "dash" {
		t.Fatalf("dash lookup failed: doc=%v err=%v", d1, err)
	}
	if err := colUnder.FindOne(ctx, datastore.Eq("_id", "1"), datastore.FindOneOptions{}, &d2); err != nil || d2["src"] != "under" {
		t.Fatalf("under lookup failed: doc=%v err=%v", d2, err)
	}

	// Custom PrimaryKey + RetentionAt (without ExpireAfter > 0).
	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name:        "tickets",
		PrimaryKey:  "code",
		RetentionAt: "expiresAt",
	}); err != nil {
		t.Fatalf("EnsureCollection tickets: %v", err)
	}
	tickets := b.Collection("domains.misc", "tickets")
	now := time.Now().UTC()
	if err := tickets.InsertMany(ctx, []any{
		datastore.Document{"code": "TK-1", "title": "Hello World", "expiresAt": now.Add(1 * time.Hour), "tags": []any{"urgent", "vip"}},
		datastore.Document{"code": "TK-2", "title": "Expired Ticket", "expiresAt": now.Add(-1 * time.Minute)},
		datastore.Document{"code": "TK-3", "title": "alpha-beta", "expiresAt": now.Add(1 * time.Hour), "note": "keep"},
	}, true); err != nil {
		t.Fatalf("InsertMany tickets: %v", err)
	}

	// Duplicate custom primary key fails with ErrDuplicateKey.
	if err := tickets.InsertOne(ctx, datastore.Document{"code": "TK-1", "title": "dup"}); !errors.Is(err, datastore.ErrDuplicateKey) {
		t.Fatalf("duplicate custom PK err = %v, want ErrDuplicateKey", err)
	}

	// Rich filter operators: Contains, Prefix, Regex, Exists(false), Not, Or, Nin.
	var found []datastore.Document
	err := tickets.Find(ctx, datastore.And(
		datastore.Or(
			datastore.Contains("title", "hello", true),
			datastore.Prefix("title", "alpha", false),
		),
		datastore.Regex("code", `^TK-\d+$`, false),
		datastore.Nin("code", []string{"TK-99"}),
		datastore.Not(datastore.Exists("note", true)),
	), datastore.FindOptions{}, &found)
	if err != nil {
		t.Fatalf("Find rich filters: %v", err)
	}
	if len(found) != 1 || found[0]["code"] != "TK-1" {
		t.Fatalf("rich filters got %+v, want [TK-1]", found)
	}

	// Invalid filter rejected even on empty/uncreated collection.
	emptyCol := b.Collection("domains.misc", "never_created")
	if err := emptyCol.Find(ctx, datastore.Regex("title", "[unclosed", false), datastore.FindOptions{}, &found); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("invalid regex on empty col err = %v, want ErrInvalidQuery", err)
	}
}
