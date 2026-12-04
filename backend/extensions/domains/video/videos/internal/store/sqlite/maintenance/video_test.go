package maintenance

import (
	"context"
	"database/sql"
	"errors"
	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
)

type txKey struct{}
type testHost struct{}

func (testHost) Runner(ctx context.Context) (Runner, error) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return nil, errors.New("no transaction")
	}
	return tx, nil
}
func (h testHost) RequireJoined(ctx context.Context) error { _, err := h.Runner(ctx); return err }
func TestVideoSequenceScansBoundedLiveArchivePagesAndNeverLowers(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "counter.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{"CREATE TABLE videos(kvid INTEGER PRIMARY KEY) STRICT", "CREATE TABLE video_archives(kvid INTEGER PRIMARY KEY) STRICT", "CREATE TABLE video_number_counter(singleton INTEGER PRIMARY KEY,value INTEGER) STRICT"} {
		exec(q)
	}
	host := testHost{}
	r, err := Repair(host, host)
	if err != nil {
		t.Fatal(err)
	}
	walk := func(apply bool) port.Checkpoint {
		t.Helper()
		p := port.Checkpoint{Owner: r.ID, Version: r.Version}
		for i := 0; i < 16; i++ {
			tx, err := db.BeginTx(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			next, end, e := r.Step(context.WithValue(t.Context(), txKey{}, tx), p, port.Batch{Apply: apply, Limit: 1})
			if e != nil {
				tx.Rollback()
				t.Fatal(e)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			p = next
			if end {
				return p
			}
		}
		t.Fatal("bounded pages failed to terminate")
		return p
	}
	get := func() int64 {
		t.Helper()
		var n int64
		if err := db.QueryRow("SELECT coalesce(max(value),-1) FROM video_number_counter").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if p := walk(false); p.Pending != 1 || get() != -1 {
		t.Fatal("missing empty sequence", p, get())
	}
	if p := walk(true); p.Changed != 1 || get() != 0 {
		t.Fatal("empty sequence repair", p, get())
	}
	exec("INSERT INTO videos VALUES(1),(7)")
	exec("INSERT INTO video_archives VALUES(8),(42)")
	if p := walk(false); p.Pending != 1 || get() != 0 {
		t.Fatal("plan altered counter", p)
	}
	if p := walk(true); p.Changed != 1 || get() != 42 {
		t.Fatal("archive high water ignored", p, get())
	}
	exec("UPDATE video_number_counter SET value=53")
	if p := walk(true); p.Changed != 0 || get() != 53 {
		t.Fatal("counter lowered", p, get())
	}
	exec("INSERT INTO video_archives VALUES(9007199254740992)")
	exec("INSERT INTO videos VALUES(-1)")
	if p := walk(true); p.Invalid != 2 || p.Changed != 0 || get() != 53 {
		t.Fatal("invalid historical identifiers", p, get())
	}
}

func TestVideoInspectionChecksActualPendingQueryPlan(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "video.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE videos(kvid INTEGER PRIMARY KEY,pending_review INTEGER,compat_ordinal INTEGER,doc_json TEXT) STRICT")
	exec("CREATE TABLE video_archives(kvid INTEGER PRIMARY KEY) STRICT")
	exec("INSERT INTO videos VALUES(1,1,1,'{}')")
	check := func(expect string) {
		t.Helper()
		tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		findings, err := Inspect(testHost{}).Inspect(context.WithValue(t.Context(), txKey{}, tx))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range findings {
			if f.ID == "videos.pending" && f.Class == expect && f.Count == 1 {
				return
			}
		}
		t.Fatal("missing pending plan", expect, findings)
	}
	exec("CREATE INDEX videos_pending_order ON videos(kvid) WHERE pending_review=1")
	check("query.no-full-candidate")
	exec("DROP INDEX videos_pending_order")
	exec("CREATE INDEX imported_pending ON videos(json_extract(doc_json,'$.editDateTime') DESC,compat_ordinal) WHERE pending_review=1")
	check("query.candidate")
}
