package driver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func windowStore(t testing.TB) (*Backend, datastore.Collection, string) {
	t.Helper()
	uri := os.Getenv("DOKIDOKI_TEST_POSTGRES_URI")
	if uri == "" {
		t.Skip("requires DOKIDOKI_TEST_POSTGRES_URI")
	}
	raw, err := Open(t.Context(), storage.Endpoint{ID: "window", Driver: "postgresql", Kind: storage.KindRelational, Locality: storage.LocalityNetworkShared, URI: uri, MaxPoolSize: 5})
	if err != nil {
		t.Fatal(err)
	}
	b := raw.(*Backend)
	name := "window_" + datastore.NewID()[:12]
	table, err := TableName(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer b.Close(ctx)
		if _, err := b.pool.Exec(ctx, "DROP TABLE IF EXISTS "+QuoteIdent(table)); err != nil {
			t.Error(err)
		}
		if _, err := b.pool.Exec(ctx, "DELETE FROM "+QuoteIdent(metaCollectionsTable)+" WHERE name=$1", name); err != nil {
			t.Error(err)
		}
	})
	if err := b.EnsureCollection(t.Context(), datastore.CollectionSpec{Name: name, Indexes: []datastore.IndexSpec{{Name: "windowPriority", Keys: []datastore.IndexKey{datastore.DescKey("priority")}}}}); err != nil {
		t.Fatal(err)
	}
	return b, b.Collection("window", name), QuoteIdent(table)
}

func queueFilter() datastore.Filter {
	now := time.Date(2026, 12, 8, 12, 0, 0, 1, time.UTC)
	return datastore.And(datastore.Eq("queue", "q"), datastore.In("kind", []string{"x", "y"}), datastore.FieldCmp("attempts", datastore.OpLt, "maxAttempts"),
		datastore.Or(datastore.And(datastore.Eq("status", "pending"), datastore.Lte("runAt", now)), datastore.And(datastore.Eq("status", "running"), datastore.Exists("leaseUntil", true), datastore.Ne("leaseUntil", nil), datastore.Lte("leaseUntil", now))))
}
func queueOrder() []datastore.SortField {
	return []datastore.SortField{datastore.Desc("priority"), datastore.Asc("runAt"), datastore.Asc("createdAt")}
}

func TestExactPostgresQueueAndBindings(t *testing.T) {
	c, err := CompileFilter(queueFilter())
	if err != nil {
		t.Fatal(err)
	}
	if !c.Exact || !strings.Contains(c.SQL, "maxAttempts") {
		t.Errorf("queue expression not exact: %s", c.SQL)
	}
	for _, f := range []datastore.Filter{
		datastore.Or(datastore.Eq("x", "value"), datastore.Regex("x", "foo", false)),
		datastore.And(datastore.Eq("x", "value"), datastore.In("y", []int{})),
	} {
		got, err := CompileFilter(f)
		if err != nil || len(got.Args) != 0 {
			t.Errorf("folded clause leaked args: %+v err=%v", got, err)
		}
	}
}

func TestPostgresQueueSkipsLockedWinner(t *testing.T) {
	b, col, table := windowStore(t)
	ctx := t.Context()
	for i := 0; i < 4; i++ {
		row := datastore.Document{"_id": fmt.Sprint(i), "queue": "q", "kind": "x", "status": "pending", "priority": 4 - i, "attempts": 0, "maxAttempts": 3, "runAt": "2026-12-08T12:00:00Z"}
		if i == 0 {
			row["attempts"] = 3
		}
		if i == 1 {
			row["runAt"] = "2026-12-08T12:00:00.000000002Z"
		}
		if err := col.InsertOne(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT _id FROM "+table+" WHERE _id='2' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	claimCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var row datastore.Document
	opts := datastore.FindOneAndUpdateOptions{Sort: queueOrder(), SkipLocked: true, ReturnAfter: true}
	mut := datastore.NewMutation().Set("status", "claimed")
	if err := col.FindOneAndUpdate(claimCtx, queueFilter(), mut, opts, &row); err != nil || row["_id"] != "3" {
		t.Fatalf("expected next unlocked due row, got %v err=%v", row, err)
	}
	if err := col.FindOneAndUpdate(claimCtx, queueFilter(), mut, opts, &row); !errors.Is(err, datastore.ErrNotFound) {
		t.Fatalf("queue should be empty: %v", err)
	}
	opts.Upsert = true
	if err := col.FindOneAndUpdate(ctx, queueFilter(), mut, opts, &row); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("invalid upsert: %v", err)
	}
}

// A fixed 2,000-row queue. Setup and teardown are outside each timed loop.
func BenchmarkPostgresWindow(b *testing.B) {
	db, col, table := windowStore(b)
	ctx := b.Context()
	_, err := db.pool.Exec(ctx, `INSERT INTO `+table+` (_id,_doc) SELECT i::text, jsonb_build_object('_id',i::text,'queue','q','kind','x','status','pending','attempts',0,'maxAttempts',3,'priority',i,'runAt','2026-12-08T12:00:00Z','padding',repeat('z',128)) FROM generate_series(1,2000) i`)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("page", func(b *testing.B) {
		f := datastore.Eq("queue", "q")
		opts := datastore.FindOptions{Sort: queueOrder(), Limit: 10, Skip: 25, Projection: []string{"priority"}}
		b.ReportAllocs()
		for b.Loop() {
			var dst []datastore.Document
			if err := col.Find(ctx, f, opts, &dst); err != nil || len(dst) != 10 || dst[0]["_id"] != "1975" {
				b.Fatalf("page len=%d err=%v", len(dst), err)
			}
		}
	})
	b.Run("claim", func(b *testing.B) {
		f := queueFilter()
		opts := datastore.FindOneAndUpdateOptions{Sort: queueOrder(), SkipLocked: true}
		mut := datastore.NewMutation().Inc("attempts", 1)
		b.ReportAllocs()
		for b.Loop() {
			var row datastore.Document
			if err := col.FindOneAndUpdate(ctx, f, mut, opts, &row); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func TestPostgresPageAndPredicateParity(t *testing.T) {
	b, col, _ := windowStore(t)
	ctx := t.Context()
	base := time.Date(2026, 12, 8, 12, 0, 0, 1, time.UTC)
	values := []any{nil, true, false, 1, 2, -1, 10, "2", "a", "", []any{nil, 2, "a"}, []any{}, []any{[]any{1}}, map[string]any{"a": true}, base.UnixMilli(), "2026-12-08T12:00:00Z", "2026-12-08T12:00:00.000000001Z", "2026-12-08T12:00:00.000000002Z", "2026-12-08T13:00:00.000000001+01:00", "2026-02-30T12:00:00Z", "2024-02-29T23:59:59Z", "2026-11-01T01:00:00-05:00"}
	var docs []datastore.Document
	for i, v := range values {
		doc := datastore.Document{"_id": fmt.Sprintf("%03d", i), "tenant": "team", "score": (i + 1) * -1, "v": v, "w": values[len(values)-1-i], "nested": map[string]any{"k": i, "secret": true}}
		if i == 0 {
			delete(doc, "w")
		}
		if err := col.InsertOne(ctx, doc); err != nil {
			t.Fatal(err)
		}
		raw, err := datastore.MarshalCanonicalJSON(doc)
		if err != nil {
			t.Fatal(err)
		}
		dec, err := datastore.UnmarshalCanonicalJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, dec)
	}
	// Reload the declaration from persisted metadata instead of the setup cache.
	b.mu.Lock()
	delete(b.metas, col.Name())
	b.mu.Unlock()
	stats, err := b.Inspect(ctx, col.Name())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, idx := range stats.Indexes {
		if idx.Name == "windowPriority" && len(idx.Keys) == 1 && idx.Keys[0] == "priority" {
			found = true
		}
	}
	if !found {
		t.Errorf("missing logical index: %+v", stats.Indexes)
	}
	for _, filter := range []datastore.Filter{
		datastore.Eq("v", "a"), datastore.Ne("v", "a"), datastore.Eq("v", true), datastore.Eq("v", nil), datastore.Ne("w", nil),
		datastore.Eq("v", 2), datastore.Lte("v", 1), datastore.Gt("v", "2"), datastore.Gte("v", true), datastore.InAny("w", nil, "a", true),
		datastore.In("v", []string{"2", "a"}), datastore.Nin("v", []int{1, 2}), datastore.Eq("v", base), datastore.Lt("v", base), datastore.Gte("v", base),
		datastore.FieldCmp("v", datastore.OpNe, "w"), datastore.FieldCmp("v", datastore.OpLte, "w"),
		datastore.Or(datastore.Eq("tenant", "nobody"), datastore.Regex("v", "^a", false)),
	} {
		var want []string
		for _, doc := range docs {
			ok, err := datastore.MatchFilter(doc, filter)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				want = append(want, doc["_id"].(string))
			}
		}
		n, err := col.Count(ctx, filter)
		if err != nil || n != int64(len(want)) {
			t.Errorf("count %v: got %d err=%v want=%d", filter, n, err, len(want))
		}
		var got []datastore.Document
		if err := col.Find(ctx, filter, datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("_id")}}, &got); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, row := range got {
			ids = append(ids, row["_id"].(string))
		}
		if strings.Join(ids, ",") != strings.Join(want, ",") {
			t.Errorf("%v got ids=%v want=%v", filter, ids, want)
		}
	}
	for _, sf := range []datastore.SortField{datastore.Desc("score"), datastore.Asc("v"), datastore.Desc("nested.k")} {
		opts := datastore.FindOptions{Sort: []datastore.SortField{sf, datastore.Asc("_id")}, Skip: 2, Limit: 4, Projection: []string{"nested.k"}}
		sorted := append([]datastore.Document(nil), docs...)
		datastore.SortDocs(sorted, opts.Sort)
		var got []datastore.Document
		if err := col.Find(ctx, datastore.Eq("tenant", "team"), opts, &got); err != nil || len(got) != 4 {
			t.Fatalf("page %v err=%v", got, err)
		}
		for i, row := range got {
			if row["_id"] != sorted[i+2]["_id"] || len(row) != 2 {
				t.Errorf("page %v[%d] got=%v want id=%v", sf, i, row, sorted[i+2]["_id"])
			}
			if _, ok := datastore.ExtractPath(row, "nested.secret"); ok {
				t.Fatal("projection leaked sibling")
			}
		}
		var one datastore.Document
		if err := col.FindOne(ctx, datastore.Eq("tenant", "team"), datastore.FindOneOptions{Sort: opts.Sort}, &one); err != nil || one["_id"] != sorted[0]["_id"] {
			t.Errorf("first row for %v: %v err=%v", sf, one, err)
		}
	}
}
