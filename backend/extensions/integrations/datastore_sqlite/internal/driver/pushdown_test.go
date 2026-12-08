package driver

import (
	"context"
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
