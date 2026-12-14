package driver

import (
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func TestPostgresProjectedColumnsDDLAndPredicateCompilation(t *testing.T) {
	spec := datastore.CollectionSpec{
		Name: "orders",
		Columns: []datastore.ProjectedColumn{
			{Field: "status", Type: datastore.ColText},
			{Field: "amount_cents", Type: datastore.ColInt64},
			{Field: "paid", Type: datastore.ColBool},
			{Field: "paid_at", Type: datastore.ColTimestampMs},
		},
	}
	ddls, err := CompileCollectionDDL(spec)
	if err != nil {
		t.Fatalf("CompileCollectionDDL: %v", err)
	}
	joined := strings.Join(ddls, "\n")
	for _, want := range []string{
		`ADD COLUMN IF NOT EXISTS "_p_status" TEXT`,
		`ADD COLUMN IF NOT EXISTS "_p_amount_cents" BIGINT`,
		`ADD COLUMN IF NOT EXISTS "_p_paid" BOOLEAN`,
		`ADD COLUMN IF NOT EXISTS "_p_paid_at" BIGINT`,
		`CREATE INDEX IF NOT EXISTS "_pr_idx_orders_status" ON "col_orders" ("_p_status")`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing expected projected column DDL %q in:\n%s", want, joined)
		}
	}

	cols, _, err := compileProjectedColumnsDDL("col_orders", spec.Columns)
	if err != nil {
		t.Fatal(err)
	}
	meta := &collectionMeta{name: "orders", tableName: "col_orders", primaryKey: "_id", columns: cols}

	compiled, err := CompileFilterWithTTLMeta(datastore.And(
		datastore.Eq("status", "settled"),
		datastore.Gte("amount_cents", 500),
	), meta)
	if err != nil {
		t.Fatalf("CompileFilterWithTTLMeta: %v", err)
	}
	if !strings.Contains(compiled.SQL, `"_p_status" =`) || !strings.Contains(compiled.SQL, `"_p_amount_cents" >=`) {
		t.Fatalf("expected projected physical columns in compiled SQL, got: %s", compiled.SQL)
	}

	ts := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)
	doc := datastore.Document{
		"_id":          "ord-1",
		"status":       "settled",
		"amount_cents": int64(1999),
		"paid":         true,
		"paid_at":      ts.Format(time.RFC3339),
	}
	insSQL := buildPGInsertStmt("col_orders", cols)
	args := buildPGRowArgs(cols, "ord-1", `{"_id":"ord-1"}`, nil, doc)
	if !strings.Contains(insSQL, `"_p_paid_at"`) || len(args) != 3+len(cols) {
		t.Fatalf("unexpected insert SQL/args: sql=%s args=%v", insSQL, args)
	}
}
