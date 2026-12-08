//go:build postgres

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
	uri := strings.TrimSpace(os.Getenv("DOKIDOKI_TEST_POSTGRES_URI"))
	if uri == "" {
		t.Fatal("DOKIDOKI_TEST_POSTGRES_URI must be set when running -tags postgres")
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

func TestPostgresExplainUsesIndexAndAvoidsWindowAgg(t *testing.T) {
	b, col, table := windowStore(t)
	ctx := t.Context()

	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: col.Name(),
		Indexes: []datastore.IndexSpec{
			{Name: "idx_account", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}},
			{Name: "idx_priority", Keys: []datastore.IndexKey{datastore.DescKey("priority")}},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Populate enough rows so the PostgreSQL planner strongly prefers index plans over Seq Scan.
	if _, err := b.pool.Exec(ctx, `INSERT INTO `+table+` (_id,_doc) SELECT 'r'||i::text, jsonb_build_object('_id','r'||i::text,'accountId','acc-'||(i%500)::text,'priority',i,'createdAt','2026-12-08T12:00:00Z','items',jsonb_build_array('elem0','elem1')) FROM generate_series(1,5000) i`); err != nil {
		t.Fatal(err)
	}
	if _, err := b.pool.Exec(ctx, `ANALYZE `+table); err != nil {
		t.Fatal(err)
	}

	// 1. Indexed scalar Eq lookup must use Index Scan / Bitmap Index Scan and never Seq Scan.
	compiledEq, err := CompileFilterWithTTL(datastore.Eq("accountId", "acc-42"))
	if err != nil {
		t.Fatal(err)
	}
	var planJSON string
	if err := b.pool.QueryRow(ctx, `EXPLAIN (FORMAT JSON) SELECT "_doc" FROM `+table+` WHERE `+compiledEq.SQL, compiledEq.Args...).Scan(&planJSON); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(planJSON, `"Seq Scan"`) {
		t.Fatalf("indexed scalar Eq regressed to Seq Scan:\n%s", planJSON)
	}
	if !strings.Contains(planJSON, `"Index Scan"`) && !strings.Contains(planJSON, `"Bitmap Index Scan"`) {
		t.Fatalf("indexed scalar Eq did not use an index scan:\n%s", planJSON)
	}

	// 2. Indexed ORDER BY ... LIMIT pageSQL must not introduce WindowAgg or Seq Scan.
	pq, err := pageSQL(strings.Trim(table, `"`), compiledEq, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("priority")},
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	var pagePlanJSON string
	if err := b.pool.QueryRow(ctx, `EXPLAIN (FORMAT JSON) `+pq, compiledEq.Args...).Scan(&pagePlanJSON); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pagePlanJSON, `"WindowAgg"`) {
		t.Fatalf("pageSQL regressed to WindowAgg:\n%s", pagePlanJSON)
	}
	if strings.Contains(pagePlanJSON, `"Seq Scan"`) {
		t.Fatalf("indexed pageSQL regressed to Seq Scan:\n%s", pagePlanJSON)
	}

	// 3. Dotted numeric path ("items.0") must match Go ExtractPath semantics (does not index JSON arrays).
	var numericMatches []datastore.Document
	if err := col.Find(ctx, datastore.Eq("items.0", "elem0"), datastore.FindOptions{Limit: 10}, &numericMatches); err != nil {
		t.Fatal(err)
	}
	if len(numericMatches) != 0 {
		t.Fatalf("items.0 erroneously matched JSON array element on PostgreSQL: got %d", len(numericMatches))
	}

	// 4. Invalid timezone offsets (>23:59) and >9 fractional digits must not parse as valid RFC3339 timestamps.
	badDocs := []datastore.Document{
		{"_id": "bad_tz", "accountId": "bad-ts", "ts": "2026-12-08T12:00:00+24:60"},
		{"_id": "bad_frac", "accountId": "bad-ts", "ts": "2026-12-08T12:00:00.1234567890Z"},
		{"_id": "good_ts", "accountId": "bad-ts", "ts": "2026-12-08T12:00:00Z"},
	}
	for _, d := range badDocs {
		if err := col.InsertOne(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	cutoff := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
	var validTS []datastore.Document
	if err := col.Find(ctx, datastore.And(datastore.Eq("accountId", "bad-ts"), datastore.Gt("ts", cutoff)), datastore.FindOptions{}, &validTS); err != nil {
		t.Fatal(err)
	}
	if len(validTS) != 1 || validTS[0]["_id"] != "good_ts" {
		t.Fatalf("invalid timestamp matched Gt(cutoff): got %+v", validTS)
	}
}
