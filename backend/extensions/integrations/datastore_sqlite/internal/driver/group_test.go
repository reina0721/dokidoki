package driver

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func TestSQLiteAggregateGroupPushdownSemanticParity(t *testing.T) {
	b, col := openQueue(t)
	ctx := t.Context()

	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "queue",
		Columns: []datastore.ProjectedColumn{
			{Field: "category", Type: datastore.ColText},
			{Field: "tier", Type: datastore.ColInt64},
			{Field: "active", Type: datastore.ColBool},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Verify GroupBy == nil AND non-nil GroupBy on a completely empty collection BEFORE inserting any rows!
	for _, emptyTC := range []struct {
		name string
		req  datastore.GroupQuery
	}{
		{
			name: "empty collection with GroupBy == nil and metrics",
			req: datastore.GroupQuery{
				Match: datastore.All(),
				Metrics: []datastore.GroupMetric{
					{As: "total", Func: datastore.AggCount},
					{As: "sumViews", Func: datastore.AggSum, Field: "views"},
					{As: "avgViews", Func: datastore.AggAvg, Field: "views"},
					{As: "minLabel", Func: datastore.AggMin, Field: "label"},
				},
			},
		},
		{
			name: "empty collection with GroupBy == nil and empty metrics",
			req:  datastore.GroupQuery{Match: datastore.All()},
		},
		{
			name: "empty collection with GroupBy keys",
			req: datastore.GroupQuery{
				Match:   datastore.All(),
				GroupBy: []string{"category"},
				Metrics: []datastore.GroupMetric{{As: "cnt", Func: datastore.AggCount}},
			},
		},
	} {
		var emptyGot []datastore.Document
		if err := col.AggregateGroup(ctx, emptyTC.req, &emptyGot); err != nil {
			t.Fatalf("%s: AggregateGroup on empty collection failed: %v", emptyTC.name, err)
		}
		if len(emptyGot) != 0 {
			t.Fatalf("%s: expected 0 rows on empty collection, got %#v", emptyTC.name, emptyGot)
		}
	}

	docs := []datastore.Document{
		{"_id": "d1", "category": "video", "tier": int64(1), "active": true, "views": int64(100), "score": float64(4.5), "label": "beta", "meta": map[string]any{"region": "ap"}, "mixed": int64(10)},
		{"_id": "d2", "category": "video", "tier": int64(1), "active": true, "views": int64(250), "score": int64(5), "label": "alpha", "meta": map[string]any{"region": "ap"}, "mixed": "twenty"},
		{"_id": "d3", "category": "music", "tier": int64(2), "active": false, "views": int64(40), "label": "gamma", "meta": map[string]any{"region": "eu"}},
		{"_id": "d4", "category": nil, "tier": int64(2), "active": false, "views": "not-a-number", "meta": map[string]any{"region": nil}},
		{"_id": "d5", "tier": int64(2), "views": nil}, // missing category and meta.region must group with nil
	}
	rawInputs := make([]any, len(docs))
	for i, d := range docs {
		rawInputs[i] = d
	}
	if err := col.InsertMany(ctx, rawInputs, true); err != nil {
		t.Fatal(err)
	}

	queries := []struct {
		name       string
		req        datastore.GroupQuery
		wantPushed bool
	}{
		{
			name: "empty match with empty GroupBy returns zero rows",
			req: datastore.GroupQuery{
				Match: datastore.Eq("category", "nonexistent"),
				Metrics: []datastore.GroupMetric{
					{As: "total", Func: datastore.AggCount},
					{As: "sumViews", Func: datastore.AggSum, Field: "views"},
				},
			},
			wantPushed: true,
		},
		{
			name: "global rollup without GroupBy",
			req: datastore.GroupQuery{
				Match: datastore.All(),
				Metrics: []datastore.GroupMetric{
					{As: "total", Func: datastore.AggCount},
					{As: "sumViews", Func: datastore.AggSum, Field: "views"},
					{As: "avgViews", Func: datastore.AggAvg, Field: "views"},
					{As: "sumScore", Func: datastore.AggSum, Field: "score"},
					{As: "minLabel", Func: datastore.AggMin, Field: "label"},
					{As: "maxLabel", Func: datastore.AggMax, Field: "label"},
				},
			},
			wantPushed: true,
		},
		{
			name: "single projected GroupBy with missing/null coalescing, Having, Sort, Skip, Limit",
			req: datastore.GroupQuery{
				Match:   datastore.All(),
				GroupBy: []string{"category"},
				Metrics: []datastore.GroupMetric{
					{As: "cnt", Func: datastore.AggCount},
					{As: "sumViews", Func: datastore.AggSum, Field: "views"},
					{As: "avgViews", Func: datastore.AggAvg, Field: "views"},
					{As: "minViews", Func: datastore.AggMin, Field: "views"},
					{As: "maxScore", Func: datastore.AggMax, Field: "score"},
					{As: "minActive", Func: datastore.AggMin, Field: "active"},
					{As: "maxActive", Func: datastore.AggMax, Field: "active"},
				},
				Having: datastore.Gte("cnt", 1),
				Sort:   []datastore.SortField{datastore.Desc("cnt"), datastore.Asc("category")},
				Skip:   0,
				Limit:  2,
			},
			wantPushed: true,
		},
		{
			name: "multi-key GroupBy including nested JSON path and bool/int projected columns",
			req: datastore.GroupQuery{
				Match:   datastore.In("tier", []int64{1, 2}),
				GroupBy: []string{"tier", "active", "meta.region"},
				Metrics: []datastore.GroupMetric{
					{As: "cnt", Func: datastore.AggCount},
					{As: "sumViews", Func: datastore.AggSum, Field: "views"},
				},
				Sort: []datastore.SortField{
					datastore.Asc("tier"),
					datastore.Desc("cnt"),
					datastore.Asc("active"),
					datastore.Asc("meta.region"),
				},
			},
			wantPushed: true,
		},
		{
			name: "Regex in Having still pushes GROUP BY to SQL and filters grouped rows in Go",
			req: datastore.GroupQuery{
				Match:   datastore.All(),
				GroupBy: []string{"category"},
				Metrics: []datastore.GroupMetric{{As: "cnt", Func: datastore.AggCount}},
				Having:  datastore.Regex("category", "^vid", false),
			},
			wantPushed: true,
		},
		{
			name: "mixed scalar families in MIN/MAX safely fall back to EvaluateGroupQuery",
			req: datastore.GroupQuery{
				Match:   datastore.Eq("category", "video"),
				GroupBy: []string{"category"},
				Metrics: []datastore.GroupMetric{
					{As: "minMixed", Func: datastore.AggMin, Field: "mixed"},
					{As: "maxMixed", Func: datastore.AggMax, Field: "mixed"},
				},
			},
			wantPushed: false,
		},
		{
			name: "GroupBy == nil fallback on mixed scalar MIN/MAX over non-empty collection",
			req: datastore.GroupQuery{
				Match: datastore.Eq("category", "video"),
				Metrics: []datastore.GroupMetric{
					{As: "total", Func: datastore.AggCount},
					{As: "minMixed", Func: datastore.AggMin, Field: "mixed"},
				},
			},
			wantPushed: false,
		},
		{
			name: "GroupBy == nil with zero metrics on non-empty collection",
			req: datastore.GroupQuery{
				Match: datastore.All(),
			},
			wantPushed: true,
		},
	}

	meta, err := b.resolveMeta(ctx, b.db, "queue", nil)
	if err != nil {
		t.Fatal(err)
	}
	nowMs := time.Now().UTC().UnixMilli()

	for _, tc := range queries {
		t.Run(tc.name, func(t *testing.T) {
			_, pushed, err := executeSQLiteGroupPushdown(ctx, b.db, meta, tc.req, nowMs)
			if err != nil {
				t.Fatalf("executeSQLiteGroupPushdown error: %v", err)
			}
			if pushed != tc.wantPushed {
				t.Fatalf("pushed = %v, want %v", pushed, tc.wantPushed)
			}

			var got []datastore.Document
			if err := col.AggregateGroup(ctx, tc.req, &got); err != nil {
				t.Fatalf("AggregateGroup: %v", err)
			}
			want, err := datastore.EvaluateGroupQuery(docs, tc.req)
			if err != nil {
				t.Fatalf("EvaluateGroupQuery: %v", err)
			}
			// Sort unsorted multi-group outputs deterministically before comparing if query had no Sort.
			if len(tc.req.Sort) == 0 && len(got) > 1 {
				sortFields := make([]datastore.SortField, len(tc.req.GroupBy))
				for i, gf := range tc.req.GroupBy {
					sortFields[i] = datastore.Asc(gf)
				}
				datastore.SortDocs(got, sortFields)
				datastore.SortDocs(want, sortFields)
			}
			if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
				t.Fatalf("parity mismatch:\ngot:  %#v\nwant: %#v", got, want)
			}
		})
	}
}

func TestSQLiteDeleteManyPushdownThrottledTTLAndCrossProcessMeta(t *testing.T) {
	ctx := t.Context()
	dbPath := filepath.Join(t.TempDir(), "shared.db")
	ep := storage.Endpoint{
		ID:       "shared-sqlite",
		Driver:   "sqlite",
		Kind:     storage.KindRelational,
		Locality: storage.LocalityEmbeddedLocal,
		Path:     dbPath,
	}

	// Process A opens the SQLite file BEFORE Process B creates any collections.
	rawA, err := Open(ctx, ep)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rawA.Close(context.Background()) }()
	bA := rawA.(*sqliteBackend)

	rawB, err := Open(ctx, ep)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rawB.Close(context.Background()) }()
	bB := rawB.(*sqliteBackend)

	// Process B creates a collection with projected columns, unique index, and TTL index.
	if err := bB.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "ephemeral_events",
		Columns: []datastore.ProjectedColumn{
			{Field: "status", Type: datastore.ColText},
		},
		Indexes: []datastore.IndexSpec{
			{Name: "uniq_code", Keys: []datastore.IndexKey{datastore.AscKey("code")}, Unique: true},
			{Name: "ttl_exp", Keys: []datastore.IndexKey{datastore.AscKey("expiresAt")}, ExpireAfter: time.Millisecond},
		},
	}); err != nil {
		t.Fatal(err)
	}

	colB := bB.Collection("domains.test", "ephemeral_events")
	now := time.Now().UTC()

	// First InsertOne triggers initial throttled TTL check; seed an already-expired row directly afterwards.
	if err := colB.InsertOne(ctx, datastore.Document{
		"_id":       "live-1",
		"code":      "C-LIVE-1",
		"status":    "done",
		"updatedAt": now.Add(-2 * time.Hour),
		"expiresAt": now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := colB.InsertOne(ctx, datastore.Document{
		"_id":       "exp-bg",
		"code":      "C-EXP-BG",
		"status":    "done",
		"updatedAt": now.Add(-3 * time.Hour),
		"expiresAt": now.Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	// Subsequent non-colliding InsertOne within the 5s throttle window MUST NOT run synchronous TTL DELETE!
	if err := colB.InsertOne(ctx, datastore.Document{
		"_id":       "live-2",
		"code":      "C-LIVE-2",
		"status":    "pending",
		"updatedAt": now,
		"expiresAt": now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	var physicalExpired int
	if err := bB.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM col_ephemeral_events WHERE _id = 'exp-bg'`).Scan(&physicalExpired); err != nil {
		t.Fatal(err)
	}
	if physicalExpired != 1 {
		t.Fatalf("expected throttled InsertOne to skip synchronous TTL DELETE within throttle window, physicalExpired=%d", physicalExpired)
	}

	// Yet inserting a document colliding with exp-bg's unique code MUST succeed immediately via collision purge retry!
	if err := colB.InsertOne(ctx, datastore.Document{
		"_id":       "live-reclaim",
		"code":      "C-EXP-BG",
		"status":    "done",
		"updatedAt": now.Add(-time.Hour),
		"expiresAt": now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("expected expired unique collision to purge and succeed, got: %v", err)
	}

	// Process A (opened BEFORE "ephemeral_events" existed!) must discover the collection on cache miss.
	colA := bA.Collection("domains.test", "ephemeral_events")
	cntA, err := colA.Count(ctx, datastore.All())
	if err != nil || cntA != 3 {
		t.Fatalf("cross-process Count on bA = (%d, %v), want (3, nil)", cntA, err)
	}
	statsA, err := bA.Inspect(ctx, "ephemeral_events")
	if err != nil || statsA.Count != 3 {
		t.Fatalf("cross-process Inspect on bA = (%+v, %v), want count=3", statsA, err)
	}

	// DeleteMany with compound projected + timestamp filter pushes down directly to SQL without affecting live-2.
	// Seed one more expired row to prove DeleteMany RowsAffected excludes already-expired rows.
	if _, err := bA.db.ExecContext(ctx,
		`INSERT INTO col_ephemeral_events (_id, _doc, _expires_at, _p_status) VALUES ('exp-raw', '{"_id":"exp-raw","code":"C-RAW","status":"done","updatedAt":"2020-01-01T00:00:00Z"}', ?, 'done')`,
		now.Add(-time.Minute).UnixMilli(),
	); err != nil {
		t.Fatal(err)
	}

	deleted, err := colA.DeleteMany(ctx, datastore.And(
		datastore.Eq("status", "done"),
		datastore.Lte("updatedAt", now.Add(-30*time.Minute)),
	))
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteMany pushed down = (%d, %v), want (2, nil)", deleted, err)
	}
	rem, err := colA.Count(ctx, datastore.All())
	if err != nil || rem != 1 {
		t.Fatalf("remaining live docs = (%d, %v), want (1, nil)", rem, err)
	}
}

func BenchmarkSQLiteAggregateGroupPushdown(b *testing.B) {
	_, col := openQueue(b)
	ctx := b.Context()
	payload := strings.Repeat("p", 512)
	batch := make([]any, 2000)
	cats := []string{"alpha", "beta", "gamma", "delta"}
	for i := range batch {
		batch[i] = datastore.Document{
			"_id":      fmt.Sprintf("row-%05d", i),
			"category": cats[i%len(cats)],
			"views":    int64(i * 3),
			"blob":     payload,
		}
	}
	if err := col.InsertMany(ctx, batch, true); err != nil {
		b.Fatal(err)
	}
	req := datastore.GroupQuery{
		Match:   datastore.All(),
		GroupBy: []string{"category"},
		Metrics: []datastore.GroupMetric{
			{As: "count", Func: datastore.AggCount},
			{As: "views", Func: datastore.AggSum, Field: "views"},
		},
		Sort:  []datastore.SortField{datastore.Desc("views")},
		Limit: 2,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var out []datastore.Document
		if err := col.AggregateGroup(ctx, req, &out); err != nil || len(out) != 2 {
			b.Fatalf("AggregateGroup len=%d err=%v", len(out), err)
		}
	}
}
