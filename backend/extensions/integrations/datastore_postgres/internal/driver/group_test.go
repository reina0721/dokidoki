package driver

import (
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func TestBuildPGGroupSQLPushdownAndFallbacks(t *testing.T) {
	meta := &collectionMeta{
		name:       "videos",
		tableName:  "col_videos",
		primaryKey: "_id",
		columns: []persistedColumnMeta{
			{Field: "category", ColumnName: "_p_category", Type: datastore.ColText},
			{Field: "tier", ColumnName: "_p_tier", Type: datastore.ColInt64},
		},
	}

	req := datastore.GroupQuery{
		Match:   datastore.Eq("category", "anime"),
		GroupBy: []string{"category", "tier", "meta.region"},
		Metrics: []datastore.GroupMetric{
			{As: "total", Func: datastore.AggCount},
			{As: "sumViews", Func: datastore.AggSum, Field: "views"},
			{As: "avgScore", Func: datastore.AggAvg, Field: "score"},
			{As: "minTitle", Func: datastore.AggMin, Field: "title"},
			{As: "maxTitle", Func: datastore.AggMax, Field: "title"},
		},
		Having: datastore.And(datastore.Gte("total", 5), datastore.Gt("sumViews", 100)),
		Sort:   []datastore.SortField{datastore.Desc("sumViews"), datastore.Asc("category")},
		Skip:   10,
		Limit:  25,
	}

	compiled, err := CompileFilterWithTTLMeta(req.Match, meta)
	if err != nil {
		t.Fatalf("CompileFilterWithTTLMeta: %v", err)
	}
	if !compiled.Exact {
		t.Fatalf("expected projected Eq filter to compile Exact=true, SQL=%s", compiled.SQL)
	}

	plan, ok, err := buildPGGroupSQL(meta, compiled, req)
	if err != nil {
		t.Fatalf("buildPGGroupSQL error: %v", err)
	}
	if !ok || !plan.windowPushed {
		t.Fatalf("expected full SQL + window pushdown, got ok=%v windowPushed=%v", ok, plan.windowPushed)
	}
	if strings.Contains(plan.sql, `SELECT "_doc"`) {
		t.Fatalf("group pushdown SQL must NOT slurp full _doc rows: %s", plan.sql)
	}
	for _, snippet := range []string{
		`GROUP BY "_p_category", "_p_tier", NULLIF((_doc#>'{meta,region}'), 'null'::jsonb)`,
		`COUNT(*)::bigint`,
		`ORDER BY _msn1 DESC NULLS LAST`,
		`LIMIT $`,
		`OFFSET $`,
	} {
		if !strings.Contains(plan.sql, snippet) {
			t.Fatalf("expected SQL to contain %q, got:\n%s", snippet, plan.sql)
		}
	}

	// Global rollup (empty GroupBy) must use GROUP BY (0=0) and alias UNION ALL null columns cleanly.
	globalPlan, ok, err := buildPGGroupSQL(meta, compiled, datastore.GroupQuery{
		Match: req.Match,
		Metrics: []datastore.GroupMetric{
			{As: "total", Func: datastore.AggCount},
			{As: "sumViews", Func: datastore.AggSum, Field: "views"},
		},
	})
	if err != nil || !ok {
		t.Fatalf("global buildPGGroupSQL: ok=%v err=%v", ok, err)
	}
	for _, want := range []string{"GROUP BY (0=0)", "0::bigint AS _mc0", "'0'::text AS _mst1", "FALSE AS _msf1"} {
		if !strings.Contains(globalPlan.sql, want) {
			t.Fatalf("expected global rollup SQL to contain %q, got:\n%s", want, globalPlan.sql)
		}
	}

	// UnwindPath and non-exact filters must safely decline SQL pushdown.
	if _, ok, err := buildPGGroupSQL(meta, compiled, datastore.GroupQuery{
		UnwindPath: "tags",
		GroupBy:    []string{"tags"},
		Metrics:    []datastore.GroupMetric{{As: "n", Func: datastore.AggCount}},
	}); err != nil || ok {
		t.Fatalf("UnwindPath must fall back safely, got ok=%v err=%v", ok, err)
	}

	nonExact, err := CompileFilterWithTTLMeta(datastore.Regex("title", "^a", false), meta)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := buildPGGroupSQL(meta, nonExact, req); err != nil || ok {
		t.Fatalf("non-exact Match filter must fall back safely, got ok=%v err=%v", ok, err)
	}

	// Throttled TTL helper must throttle repeated invocations within pgTTLPurgeInterval.
	b := &Backend{lastTTLPurge: map[string]int64{}}
	if !b.shouldPurgeTTL("col_sessions") {
		t.Fatal("first shouldPurgeTTL call should allow purge")
	}
	if b.shouldPurgeTTL("col_sessions") {
		t.Fatal("immediate second shouldPurgeTTL call must be throttled")
	}
}
