package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
)

type measuredQuery struct {
	Text string
	Args []any
}

type queryRecorder struct {
	host
	queries []measuredQuery
}

func (d *queryRecorder) Runner(ctx context.Context) (Runner, error) {
	r, err := d.host.Runner(ctx)
	if err != nil {
		return nil, err
	}
	return measuredRunner{r, d}, nil
}

type measuredRunner struct {
	Runner
	record *queryRecorder
}

func (r measuredRunner) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	r.record.queries = append(r.record.queries, measuredQuery{query, args})
	return r.Runner.QueryContext(ctx, query, args...)
}
func (r measuredRunner) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	r.record.queries = append(r.record.queries, measuredQuery{query, args})
	return r.Runner.QueryRowContext(ctx, query, args...)
}

func TestSQLiteKeywordListIndexedRoundTrips(t *testing.T) {
	h := fixture(t)
	_, err := h.db.Exec(`WITH RECURSIVE items(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM items WHERE i<200)
		INSERT INTO block_rules(wire_id,owner_uuid,kind,value,created_ms) SELECT json_quote('capacity-' || i),'reader','keyword','capacity-' || i,i FROM items`)
	if err != nil {
		t.Fatal(err)
	}
	r := queryRecorder{host: h}
	b := Blocks{DB: &r, Tx: h, Boundary: h}
	type measurement struct {
		Rows, Statements int
		Plans            []string
	}
	var result []measurement
	for _, size := range []int64{1, 20, 200} {
		r.queries = nil
		q := list.Window{Owner: "reader", Kind: "keyword", Page: 1, Size: size}
		if size == 200 {
			q.Page = 0
		}
		p, err := b.Page(t.Context(), q)
		if err != nil || p.Count != 200 || int64(len(p.Items)) != size || len(r.queries) != 2 {
			t.Fatalf("window %d count %d items %d queries %d: %v", size, p.Count, len(p.Items), len(r.queries), err)
		}
		sample := measurement{Rows: len(p.Items), Statements: len(r.queries)}
		for i, q := range r.queries {
			rows, err := h.db.Query("EXPLAIN QUERY PLAN "+q.Text, q.Args...)
			if err != nil {
				t.Fatal(err)
			}
			var plan []string
			for rows.Next() {
				var id, parent, unused int
				var step string
				if err = rows.Scan(&id, &parent, &unused, &step); err != nil {
					rows.Close()
					t.Fatal(err)
				}
				plan = append(plan, step)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				t.Fatal(err)
			}
			detail := strings.Join(plan, " | ")
			if !strings.Contains(detail, "SEARCH block_rules USING") || strings.Contains(detail, "SCAN block_rules") || i == 1 && !strings.Contains(detail, "block_rules_page") {
				t.Fatalf("window %d statement %d did not use the owner's index: %s", size, i, detail)
			}
			sample.Plans = append(sample.Plans, detail)
		}
		result = append(result, sample)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(string(data))
	if dir := os.Getenv("DOKIDOKI_EDITION_EVIDENCE"); dir != "" {
		if err = os.WriteFile(filepath.Join(dir, "sqlite-keyword-list-plan.json"), append(data, '\n'), 0600); err != nil {
			t.Fatal(fmt.Errorf("write list evidence: %w", err))
		}
	}
}
