package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/history/api"
	_ "modernc.org/sqlite"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type owner struct {
	db    *sql.DB
	scope transaction.Owner
	lost  bool
}
type txKey struct{}

func (h *owner) Runner(ctx context.Context) (Runner, error) {
	view, err := h.scope.View(ctx)
	if err != nil {
		return nil, err
	}
	if view == transaction.Active {
		return ctx.Value(txKey{}).(*sql.Tx), nil
	}
	return h.db, nil
}
func (h *owner) View(ctx context.Context) (transaction.View, error) { return h.scope.View(ctx) }
func (h *owner) RequireJoined(ctx context.Context) error {
	v, err := h.View(ctx)
	if err == nil && v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return err
}
func (h *owner) Within(ctx context.Context, f func(context.Context) error) error {
	v, err := h.View(ctx)
	if err != nil {
		return err
	}
	if v == transaction.Active {
		return f(ctx)
	}
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ctx, end, err := h.scope.Enter(context.WithValue(ctx, txKey{}, tx), transaction.Active)
	if err != nil {
		return err
	}
	defer end()
	if err = f(ctx); err != nil {
		return err
	}
	return tx.Commit()
}
func (h *owner) OwnCommit(ctx context.Context, f func(context.Context) error) error {
	v, err := h.View(ctx)
	if err != nil {
		return err
	}
	if v == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	err = h.Within(ctx, f)
	if err == nil && h.lost {
		return transaction.ErrCommitUnknown
	}
	return err
}
func fixture(t *testing.T) (Writer, *owner) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "history.db")+"?_pragma=busy_timeout(6000)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range Schema() {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	o := &owner{db: db}
	return Writer{Database: o, Tx: o, Boundary: o}, o
}
func TestSQLiteWatchConfirmsOnlyUniqueCommittedDailyFacts(t *testing.T) {
	w, h := fixture(t)
	ctx := t.Context()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 3, 10, 13, 0, 0, 0, loc)
	ev := api.Observation{UUID: "u", UID: 9, Video: 8, At: now}
	start, end := ev.Window()
	if end-start != 23*int64(time.Hour/time.Millisecond) {
		t.Fatal(start, end)
	}
	sentinel := errors.New("rollback")
	err = h.Within(ctx, func(tx context.Context) error {
		if !w.Independent(tx) {
			t.Fatal("active transaction exposed to shared worker")
		}
		if err := w.Write(tx, ev); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	var n int
	if err = h.db.QueryRow("SELECT count(*) FROM watch_facts").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	h.lost = true
	yes, err := w.Shared(ctx, ev, func() bool { return true })
	if err != nil || !yes {
		t.Fatal("cannot confirm completed write", yes, err)
	}
	h.lost = false
	var wg sync.WaitGroup
	errorsCh := make(chan error, 12)
	for range 12 {
		wg.Go(func() { errorsCh <- w.Write(ctx, ev) })
	}
	wg.Wait()
	close(errorsCh)
	for e := range errorsCh {
		if e != nil {
			t.Fatal(e)
		}
	}
	if err = h.db.QueryRow("SELECT count(*) FROM watch_facts").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err = h.db.Exec(`INSERT INTO watch_facts(wire_id,owner_uuid,uid,kvid,watched_ms) VALUES('older','u',9,8,?)`, end); err != nil {
		t.Fatal(err)
	}
	yes, err = w.Shared(ctx, ev, func() bool { return true })
	if err != nil || yes {
		t.Fatal("ambiguous fact shared", yes, err)
	}
	next := ev
	next.At = time.UnixMilli(end).In(loc)
	if err = w.Write(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err = h.db.QueryRow("SELECT count(*) FROM watch_facts").Scan(&n); err != nil || n != 2 {
		t.Fatal("midnight did not match both windows", n, err)
	}
}

type sources struct{}

func (sources) CommunityProfileSourceV1() string { return "profiles_for_history" }
func (sources) HistoryVideoSourceV1() string     { return "videos_for_history" }
func TestSQLiteHistoryKeepsLegacyAnchorAndFiltersAllIDsBeforeDroppingOrphans(t *testing.T) {
	w, h := fixture(t)
	ctx := t.Context()
	for _, stmt := range []string{
		`CREATE TABLE videos_for_history(kvid,video_id_json,title_json,image_json,uploaded_json,watched_json,duration_json,description_json,uploader_id_json)`,
		`CREATE TABLE profiles_for_history(uuid,uid_json,username_json)`,
		`INSERT INTO videos_for_history VALUES(12,'12','"星Star"',NULL,NULL,NULL,NULL,NULL,'7')`,
		`INSERT INTO profiles_for_history VALUES('reader','7','"昵称"')`,
		`INSERT INTO history_entries(wire_id,owner_uuid,uid,category,entry_id,anchor_json,updated_ms,extras_json) VALUES('9007199254740993','reader',7,'video','12','"old"',10,'{"legacy":{"x":null}}')`,
	} {
		if _, err := h.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	stamp := time.UnixMilli(21)
	if err := w.RecordHistory(ctx, "reader", 7, 12, stamp); err != nil {
		t.Fatal(err)
	}
	var anchor string
	if err := h.db.QueryRow("SELECT anchor_json FROM history_entries").Scan(&anchor); err != nil || anchor != `"old"` {
		t.Fatal(anchor, err)
	}
	raw, err := w.MergeBrowsingHistory(ctx, "reader", 7, "video", "12", nil, 31)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err = json.Unmarshal(raw, &obj); err != nil || string(obj["_id"]) != "9007199254740993" || string(obj["anchor"]) != "null" || string(obj["legacy"]) != `{"x":null}` {
		t.Fatal(string(raw), err)
	}
	query := Filter{Database: h, Profiles: sources{}, Videos: sources{}}
	rows, err := query.FilterBrowsingHistory(ctx, 7, "(?<=星)star")
	if err != nil || len(rows) != 1 || string(rows[0].Uploader) != `"昵称"` || string(rows[0].Anchor) != "null" {
		t.Fatal(rows, err)
	}
	if _, err = h.db.Exec(`INSERT INTO history_entries(wire_id,uid,category,entry_id) VALUES('"orphan"',7,'video','2147483648')`); err != nil {
		t.Fatal(err)
	}
	if _, err = query.FilterBrowsingHistory(ctx, 7, "nomatch"); err == nil {
		t.Fatal("invalid 32-bit history key disappeared in join")
	}
	if _, err = h.db.Exec(`UPDATE history_entries SET invalid_fields='{"legacy":true}' WHERE entry_id='12'`); err != nil {
		t.Fatal(err)
	}
	raw, err = w.MergeBrowsingHistory(ctx, "reader", 7, "video", "12", new("changed"), 79)
	if err != nil || json.Valid(raw) {
		t.Fatal("serialization must fail after commit", err, string(raw))
	}
	if err = h.db.QueryRow("SELECT anchor_json FROM history_entries WHERE entry_id='12'").Scan(&anchor); err != nil || anchor != `"changed"` {
		t.Fatal(anchor, err)
	}
}
