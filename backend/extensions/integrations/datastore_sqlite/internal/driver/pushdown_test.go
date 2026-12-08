package driver

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func openQueue(t testing.TB) (*sqliteBackend, datastore.Collection) {
	t.Helper()
	b, err := Open(t.Context(), storage.Endpoint{ID: "queue-sqlite", Driver: "sqlite", Kind: storage.KindRelational, Locality: storage.LocalityEmbeddedLocal, Path: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := b.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return b.(*sqliteBackend), b.Collection("domains.test", "queue")
}

func dueFilter(now time.Time) datastore.Filter {
	return datastore.And(
		datastore.Eq("queue", "default"),
		datastore.FieldCmp("attempts", datastore.OpLt, "maxAttempts"),
		datastore.Or(
			datastore.And(datastore.Eq("status", "pending"), datastore.Lte("runAt", now)),
			datastore.And(datastore.Eq("status", "running"), datastore.Exists("leaseUntil", true),
				datastore.Ne("leaseUntil", nil), datastore.Lte("leaseUntil", now)),
		),
		datastore.In("kind", []string{"build", "email"}),
	)
}

func queueOrder() []datastore.SortField {
	return []datastore.SortField{datastore.Desc("priority"), datastore.Asc("runAt"), datastore.Asc("createdAt")}
}

func queueFixture(t testing.TB, c datastore.Collection, n int) time.Time {
	t.Helper()
	now := time.Date(2026, 12, 8, 12, 0, 0, 550000001, time.UTC)
	docs := make([]any, 0, n)
	payload := strings.Repeat("x", 1024)
	for i := 0; i < n; i++ {
		deadline := now.Add(time.Duration(i+1) * time.Nanosecond)
		if i < 3 {
			deadline = now.Add(time.Duration(i-2) * time.Nanosecond)
		}
		d := datastore.Document{"_id": fmt.Sprintf("job-%04d", i), "queue": "default", "status": "pending", "kind": "build", "attempts": 0, "maxAttempts": 3, "priority": i, "runAt": deadline, "createdAt": now, "payload": payload}
		if i == 1 {
			d["attempts"] = 3
		}
		if i%2 == 0 {
			d["status"] = "running"
			d["leaseUntil"] = deadline
		}
		docs = append(docs, d)
	}
	if err := c.InsertMany(t.Context(), docs, true); err != nil {
		t.Fatal(err)
	}
	return now
}

func TestDuePredicateRejectsFutureLeasesAndExhaustedRowsInSQL(t *testing.T) {
	b, c := openQueue(t)
	now := queueFixture(t, c, 64)
	p := compilePushdownWhere(dueFilter(now))
	if p.where == "" {
		t.Fatal("due filter not compiled")
	}
	var candidates int
	if err := b.db.QueryRowContext(t.Context(), "SELECT count(*) FROM col_queue WHERE "+p.where, p.args...).Scan(&candidates); err != nil {
		t.Fatal(err)
	}
	if candidates != 2 {
		t.Fatalf("SQLite returned %d candidates, want two eligible rows", candidates)
	}
}

func BenchmarkSQLiteQueue(b *testing.B) {
	_, c := openQueue(b)
	now := queueFixture(b, c, 1024)
	page := datastore.FindOptions{Sort: queueOrder(), Skip: 200, Limit: 10, Projection: []string{"priority"}}
	claim := datastore.FindOneAndUpdateOptions{Sort: queueOrder(), ReturnAfter: true}
	where := datastore.Eq("queue", "default")
	due := dueFilter(now)
	mutation := datastore.NewMutation().Inc("touches", 1)
	b.Run("page", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var docs []datastore.Document
			if err := c.Find(b.Context(), where, page, &docs); err != nil || len(docs) != 10 || docs[0]["_id"] != "job-0823" {
				b.Fatalf("page length=%d err=%v", len(docs), err)
			}
		}
	})
	b.Run("count", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if n, err := c.Count(b.Context(), where); err != nil || n != 1024 {
				b.Fatalf("count=%d err=%v", n, err)
			}
		}
	})
	b.Run("claim", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var doc datastore.Document
			if err := c.FindOneAndUpdate(b.Context(), due, mutation, claim, &doc); err != nil || doc["_id"] != "job-0002" {
				b.Fatalf("claim id=%v err=%v", doc["_id"], err)
			}
		}
	})
}

func TestSQLPageAndCountMatchDocumentSemantics(t *testing.T) {
	_, c := openQueue(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	var docs []datastore.Document
	var inputs []any
	for i, value := range []any{
		nil, false, true, int64(0), int64(1), float64(1.25), int64(9007199254740993), "1",
		[]any{"1", int64(1)}, []any{nil}, []any{}, map[string]any{"score": int64(5)}, []any{map[string]any{"score": int64(5)}},
		now.Format(time.RFC3339Nano), now.Add(time.Nanosecond).Format(time.RFC3339Nano), now.UnixMilli(), "2026-12-08T13:00:00+01:00",
		"2026-12-08T12:00:00.000Z", "2026-12-08T11:99:99Z", "2025-02-30T00:00:00Z", "2026-12-08T11:01:03.12x1Z",
	} {
		d := datastore.Document{"_id": fmt.Sprint(i), "value": value, "other": int64(1), "rank": int64(i % 4)}
		docs = append(docs, d)
		inputs = append(inputs, d)
	}
	missing := datastore.Document{"_id": "absent", "rank": int64(0)}
	docs = append(docs, missing)
	inputs = append(inputs, missing)
	if err := c.InsertMany(ctx, inputs, true); err != nil {
		t.Fatal(err)
	}
	for _, filter := range []datastore.Filter{
		datastore.All(), datastore.Eq("value", nil), datastore.Ne("value", nil), datastore.Eq("value", true),
		datastore.Eq("value", int64(1)), datastore.In("value", []string{"1"}), datastore.Eq("value.score", 5),
		datastore.FieldCmp("value", datastore.OpLt, "other"), datastore.FieldCmp("value", datastore.OpNe, "other"),
		datastore.Lte("value", now), datastore.Gte("value", now), datastore.Eq("value", now),
		datastore.And(datastore.Gt("rank", -1), datastore.Contains("value", "T", false)),
	} {
		var expected []datastore.Document
		for _, d := range docs {
			ok, err := datastore.MatchFilter(d, filter)
			if err != nil {
				t.Fatal(err)
			}
			if ok {
				expected = append(expected, d)
			}
		}
		if n, err := c.Count(ctx, filter); err != nil || n != int64(len(expected)) {
			t.Errorf("Count(%+v)=%d, want %d, err=%v", filter, n, len(expected), err)
		}
		for _, order := range [][]datastore.SortField{{datastore.Desc("rank")}, {datastore.Asc("value")}, nil} {
			sorted := append([]datastore.Document(nil), expected...)
			datastore.SortDocs(sorted, order)
			for skip := 0; skip <= len(expected); skip += 3 {
				var got []datastore.Document
				if err := c.Find(ctx, filter, datastore.FindOptions{Sort: order, Skip: int64(skip), Limit: 3}, &got); err != nil {
					t.Fatal(err)
				}
				want := sorted[skip:min(skip+3, len(sorted))]
				if len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
					t.Errorf("Find(%+v) order=%v skip=%d got=%v want=%v", filter, order, skip, got, want)
					break
				}
			}
		}
	}
}

func TestTimeComparisonRejectsInvalidTextBeforeLimit(t *testing.T) {
	_, c := openQueue(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := c.InsertMany(ctx, []any{
		datastore.Document{"_id": "malformed", "when": "2026-11-31T00:00:00Z"},
		datastore.Document{"_id": "bad-hour", "when": "2026-10-31T24:00:00Z"},
		datastore.Document{"_id": "bad-fraction", "when": "2026-10-31T23:59:59.0x1Z"},
		datastore.Document{"_id": "valid", "when": now},
		datastore.Document{"_id": "future", "when": now.Add(time.Nanosecond)},
	}, true); err != nil {
		t.Fatal(err)
	}
	filter := datastore.Lte("when", now)
	if n, err := c.Count(ctx, filter); err != nil || n != 1 {
		t.Errorf("time count=%d err=%v, want 1", n, err)
	}
	var doc datastore.Document
	if err := c.FindOne(ctx, filter, datastore.FindOneOptions{}, &doc); err != nil || doc["_id"] != "valid" {
		t.Fatalf("time winner=%v err=%v", doc, err)
	}
}

func TestSQLiteBoundedSelection(t *testing.T) {
	b, c := openQueue(t)
	now := queueFixture(t, c, 64)
	meta := b.lookupMeta(c.Name(), nil)
	for _, tc := range []struct {
		name   string
		filter datastore.Filter
		page   datastore.FindOptions
		ids    []string
	}{
		{"page", datastore.Eq("queue", "default"), datastore.FindOptions{Sort: queueOrder(), Skip: 5, Limit: 2}, []string{"job-0058", "job-0057"}},
		{"due", dueFilter(now), datastore.FindOptions{Sort: queueOrder(), Limit: 1}, []string{"job-0002"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stmt, args, err := selectCandidates(meta, tc.filter, now.UnixMilli()).pageSQL(tc.page)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stmt, " ORDER BY ") || !strings.Contains(stmt, " LIMIT ?") || tc.page.Skip > 0 && !strings.Contains(stmt, " OFFSET ?") {
				t.Fatalf("unbounded SQL %s", stmt)
			}
			var ids []string
			retry, err := scanSelected(t.Context(), b.db, stmt, args, tc.filter, func(row storedRow) { ids = append(ids, row.id) }, true)
			if err != nil || retry || !reflect.DeepEqual(ids, tc.ids) {
				t.Fatalf("bounded page returned %v, want %v, retry=%v err=%v", ids, tc.ids, retry, err)
			}
		})
	}
}

func explainSQLitePlan(t *testing.T, b *sqliteBackend, query string, args ...any) string {
	t.Helper()
	rows, err := b.db.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN %q: %v", query, err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestSQLiteCorrectnessAndIndexPreservation(t *testing.T) {
	b, c := openQueue(t)
	ctx := t.Context()
	if err := b.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "queue",
		Indexes: []datastore.IndexSpec{
			{Name: "idx_account", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}},
			{Name: "idx_score", Keys: []datastore.IndexKey{datastore.AscKey("score")}},
		},
		RetentionAt: "expiresAt",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. RFC3339 "Z" must sort strictly before ".5Z".
	if err := c.InsertMany(ctx, []any{
		datastore.Document{"_id": "frac", "accountId": "acc-1", "status": "active", "ts": "2026-01-01T00:00:00.5Z"},
		datastore.Document{"_id": "whole", "accountId": "acc-2", "status": "active", "ts": "2026-01-01T00:00:00Z"},
	}, true); err != nil {
		t.Fatal(err)
	}
	var ordered []datastore.Document
	if err := c.Find(ctx, datastore.All(), datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("ts")}}, &ordered); err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 2 || ordered[0]["_id"] != "whole" || ordered[1]["_id"] != "frac" {
		t.Fatalf("RFC3339 Z vs .5Z sort broken: got %v, want [whole frac]", ordered)
	}

	// 2. OpExists with time.Time value must not generate broken SQL "() OR (...)".
	if _, err := c.Count(ctx, datastore.Filter{Op: datastore.OpExists, Field: "ts", Value: time.Now().UTC()}); err != nil {
		t.Fatalf("OpExists with time.Time value failed: %v", err)
	}

	// 3. Negative Skip or Limit must fail with ErrInvalidQuery.
	var tmp []datastore.Document
	if err := c.Find(ctx, datastore.All(), datastore.FindOptions{Skip: -1}, &tmp); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("negative Skip expected ErrInvalidQuery, got %v", err)
	}
	if err := c.Find(ctx, datastore.All(), datastore.FindOptions{Limit: -2}, &tmp); !errors.Is(err, datastore.ErrInvalidQuery) {
		t.Fatalf("negative Limit expected ErrInvalidQuery, got %v", err)
	}

	// 4. Compound And(Eq("_id", ...), ...) must use primary key index (SEARCH, not SCAN).
	meta := b.lookupMeta("queue", nil)
	nowMs := time.Now().UTC().UnixMilli()
	pkSel := selectCandidates(meta, datastore.And(datastore.Eq("_id", "whole"), datastore.Eq("status", "active")), nowMs)
	pkPlan := explainSQLitePlan(t, b, "SELECT _id, _doc"+pkSel.source, pkSel.args...)
	if strings.Contains(pkPlan, "SCAN col_queue") || !strings.Contains(pkPlan, "SEARCH col_queue USING INDEX") {
		t.Fatalf("compound _id query lost PK index:\nSQL: %s\nPLAN:\n%s", pkSel.source, pkPlan)
	}

	// 5. Indexed scalar Eq / In must use expression index (SEARCH ... USING INDEX, zero SCAN).
	eqSel := selectCandidates(meta, datastore.Eq("accountId", "acc-1"), nowMs)
	eqPlan := explainSQLitePlan(t, b, "SELECT _id, _doc"+eqSel.source, eqSel.args...)
	if strings.Contains(eqPlan, "SCAN col_queue") || !strings.Contains(eqPlan, "USING INDEX") {
		t.Fatalf("indexed scalar Eq lost B-tree index:\nSQL: %s\nPLAN:\n%s", eqSel.source, eqPlan)
	}
	inSel := selectCandidates(meta, datastore.In("accountId", []string{"acc-1", "acc-2"}), nowMs)
	inPlan := explainSQLitePlan(t, b, "SELECT _id, _doc"+inSel.source, inSel.args...)
	if strings.Contains(inPlan, "SCAN col_queue") || !strings.Contains(inPlan, "USING INDEX") {
		t.Fatalf("indexed scalar In lost B-tree index:\nSQL: %s\nPLAN:\n%s", inSel.source, inPlan)
	}
	intSel := selectCandidates(meta, datastore.Eq("score", int64(5)), nowMs)
	intPlan := explainSQLitePlan(t, b, "SELECT _id, _doc"+intSel.source, intSel.args...)
	if strings.Contains(intPlan, "SCAN col_queue") || !strings.Contains(intPlan, "USING INDEX") {
		t.Fatalf("indexed integer Eq lost B-tree index:\nSQL: %s\nPLAN:\n%s", intSel.source, intPlan)
	}

	// 6. pageSQL with UNION ALL places ORDER BY on the outer query (never only inside a branch).
	pageStmt, _, err := eqSel.pageSQL(datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("ts")}, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pageStmt, "UNION ALL") || !strings.HasSuffix(pageStmt, "ORDER BY _ord ASC") {
		t.Fatalf("UNION ALL query must carry outer ORDER BY _ord ASC, got: %s", pageStmt)
	}

	// 7. Non-upsert FindOneAndUpdate does NOT run purgeExpiredTx DELETE on every claim.
	expiredAt := time.Now().UTC().Add(-time.Hour).UnixMilli()
	if _, err := b.db.ExecContext(ctx, `INSERT INTO col_queue (_id, _doc, _expires_at) VALUES ('exp-1', '{"_id":"exp-1","status":"expired"}', ?)`, expiredAt); err != nil {
		t.Fatal(err)
	}
	var claimed datastore.Document
	if err := c.FindOneAndUpdate(ctx, datastore.Eq("_id", "whole"), datastore.NewMutation().Set("status", "claimed"), datastore.FindOneAndUpdateOptions{ReturnAfter: true}, &claimed); err != nil {
		t.Fatal(err)
	}
	var rawExpCount int
	if err := b.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM col_queue WHERE _id = 'exp-1'`).Scan(&rawExpCount); err != nil {
		t.Fatal(err)
	}
	if rawExpCount != 1 {
		t.Fatalf("non-upsert FindOneAndUpdate unexpectedly ran purgeExpiredTx DELETE under writeMu (remaining expired rows=%d)", rawExpCount)
	}
}
