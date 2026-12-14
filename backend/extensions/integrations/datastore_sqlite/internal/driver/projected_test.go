package driver

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/storage"
)

func TestSQLiteHybridProjectedColumnsBackfillAndOnlineSnapshot(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "hybrid.db")
	rawBackend, err := Open(ctx, storage.Endpoint{
		ID:      "sqlite_hybrid",
		Driver:  "sqlite",
		Kind:    storage.KindRelational,
		Path:    dbPath,
		Options: map[string]string{"busy_timeout": "12000"},
	})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = rawBackend.Close(ctx) }()

	// Seed a document BEFORE projected columns are declared to prove online ALTER TABLE + backfill.
	col := rawBackend.Collection("domains.videos", "videos")
	t0 := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)
	if err := col.InsertOne(ctx, map[string]any{
		"_id":        "v-legacy",
		"status":     "published",
		"views":      int64(420),
		"active":     true,
		"created_at": t0.Format(time.RFC3339),
	}); err != nil {
		t.Fatalf("InsertOne legacy: %v", err)
	}

	// Upgrade collection schema with Hybrid Projected Typed Columns.
	if err := rawBackend.EnsureCollection(ctx, datastore.CollectionSpec{
		Name: "videos",
		Columns: []datastore.ProjectedColumn{
			{Field: "status", Type: datastore.ColText},
			{Field: "views", Type: datastore.ColInt64},
			{Field: "active", Type: datastore.ColBool},
			{Field: "created_at", Type: datastore.ColTimestampMs},
		},
	}); err != nil {
		t.Fatalf("EnsureCollection with projected columns: %v", err)
	}

	// Insert new documents including an array-valued status to prove multikey safety alongside projected scalar column.
	if err := col.InsertMany(ctx, []any{
		map[string]any{"_id": "v-2", "status": "published", "views": int64(1500), "active": true, "created_at": t0.Add(time.Hour).Format(time.RFC3339)},
		map[string]any{"_id": "v-3", "status": "draft", "views": int64(10), "active": false, "created_at": t0.Add(2 * time.Hour).Format(time.RFC3339)},
		map[string]any{"_id": "v-arr", "status": []string{"featured", "published"}, "views": int64(9000), "active": true, "created_at": t0.Add(3 * time.Hour).Format(time.RFC3339)},
	}, true); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	// Verify query pushdown hits both projected scalar column rows (including backfilled v-legacy) AND multikey array row!
	var hits []map[string]any
	if err := col.Find(ctx, datastore.And(
		datastore.Eq("status", "published"),
		datastore.Gt("views", 100),
	), datastore.FindOptions{Sort: []datastore.SortField{{Field: "views", Desc: true}}}, &hits); err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(hits) != 3 || hits[0]["_id"] != "v-arr" || hits[1]["_id"] != "v-2" || hits[2]["_id"] != "v-legacy" {
		t.Fatalf("unexpected hybrid projected Find results: %+v", hits)
	}

	// Verify physical SQLite query plan uses projected index _p_status.
	sb := rawBackend.(*sqliteBackend)
	rows, err := sb.db.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT _id FROM col_videos WHERE _p_status = 'published'`)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	var planLines []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		planLines = append(planLines, detail)
	}
	_ = rows.Close()
	if joined := strings.Join(planLines, " | "); !strings.Contains(joined, "___proj_status") {
		t.Fatalf("expected query plan to use projected physical index, got: %s", joined)
	}

	// Verify OnlineSnapshotter.ExportSnapshot produces a clean readable SQLite backup while live DB stays open.
	snapter, ok := rawBackend.(datastore.OnlineSnapshotter)
	if !ok {
		t.Fatal("expected sqliteBackend to implement datastore.OnlineSnapshotter")
	}
	snapPath := filepath.Join(t.TempDir(), "backups", "videos_snap.db")
	if err := snapter.ExportSnapshot(ctx, snapPath); err != nil {
		t.Fatalf("ExportSnapshot: %v", err)
	}

	snapBackend, err := Open(ctx, storage.Endpoint{
		ID:     "snap_verify",
		Driver: "sqlite",
		Kind:   storage.KindRelational,
		Path:   snapPath,
	})
	if err != nil {
		t.Fatalf("Open snapshot: %v", err)
	}
	defer func() { _ = snapBackend.Close(ctx) }()

	cnt, err := snapBackend.Collection("domains.videos", "videos").Count(ctx, datastore.Eq("active", true))
	if err != nil || cnt != 3 {
		t.Fatalf("expected 3 active records in online snapshot, got cnt=%d err=%v", cnt, err)
	}
}
