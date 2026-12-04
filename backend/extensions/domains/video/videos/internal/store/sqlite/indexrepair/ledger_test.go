package indexrepair

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	_ "modernc.org/sqlite"
	"path/filepath"
	"testing"
	"time"
)

type host struct {
	db    *sql.DB
	owner transaction.Owner
}
type txkey struct{}

func (h *host) View(ctx context.Context) (transaction.View, error) { return h.owner.View(ctx) }
func (h *host) RequireJoined(ctx context.Context) error {
	v, e := h.View(ctx)
	if e != nil {
		return e
	}
	if v != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}
func (h *host) Runner(ctx context.Context) (Runner, error) {
	if _, e := h.View(ctx); e != nil {
		return nil, e
	}
	if tx, ok := ctx.Value(txkey{}).(*sql.Tx); ok {
		return tx, nil
	}
	return h.db, nil
}
func (h *host) Within(ctx context.Context, f func(context.Context) error) error {
	if h.RequireJoined(ctx) == nil {
		return f(ctx)
	}
	return h.OwnCommit(ctx, f)
}
func (h *host) OwnCommit(ctx context.Context, f func(context.Context) error) error {
	v, e := h.View(ctx)
	if e != nil {
		return e
	}
	if v == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	tx, e := h.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	ctx, end, e := h.owner.Enter(context.WithValue(ctx, txkey{}, tx), transaction.Active)
	if e != nil {
		return e
	}
	defer end()
	if e = f(ctx); e != nil {
		return e
	}
	return tx.Commit()
}
func fixture(t *testing.T) (*host, Ledger) {
	t.Helper()
	db, e := sql.Open("sqlite", filepath.Join(t.TempDir(), "video.db")+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(3000)")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, q := range append(Schema(), `CREATE TABLE videos(kvid INTEGER PRIMARY KEY,doc_json TEXT)`, `CREATE TABLE video_archives(kvid INTEGER PRIMARY KEY,doc_json TEXT)`) {
		if _, e = db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	h := &host{db: db}
	cfg := indexstate.Defaults()
	cfg.Hold = time.Millisecond
	cfg.Lease = time.Minute
	cfg.MaxAttempts = 2
	return h, Ledger{DB: h, Boundary: h, Cfg: cfg}
}
func TestSQLiteReviewProofAndRecoveryClaims(t *testing.T) {
	h, l := fixture(t)
	ctx := t.Context()
	sentinel := errors.New("rolled back")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := h.db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	intent := api.ReviewIntent{OperationID: "op1", Identity: "identity", Revision: 17, Actor: "actor", UID: 7, Change: api.Approve, Publish: true, Source: api.IndexSource{Title: json.RawMessage(`"projected"`)}}
	begin := func() int64 {
		t.Helper()
		var g int64
		e := h.OwnCommit(ctx, func(tx context.Context) error { var e error; g, e = l.BeginReview(tx, 5, intent); return e })
		if e != nil {
			t.Fatal(e)
		}
		return g
	}
	if _, e := l.BeginReview(ctx, 5, intent); !errors.Is(e, transaction.ErrNotJoined) {
		t.Fatal(e)
	}
	if e := h.Within(ctx, func(tx context.Context) error {
		if _, e := l.BeginReview(tx, 5, intent); e != nil {
			return e
		}
		return sentinel
	}); e != sentinel {
		t.Fatal(e)
	}
	g := begin()
	if g != 1 {
		t.Fatal("rolled back generation survived", g)
	}
	var op, actor, identity, target string
	var rev int64
	if e := h.db.QueryRow("SELECT operation_id,actor_uuid,expected_identity,expected_revision,target_title FROM video_index_repairs WHERE kvid=5").Scan(&op, &actor, &identity, &rev, &target); e != nil || op != "op1" || actor != "actor" || identity != "identity" || rev != 17 || target != `"projected"` {
		t.Fatal(op, actor, identity, rev, target, e)
	}
	exec("UPDATE video_index_repairs SET due_ms=0 WHERE kvid=5")
	if _, ok, e := l.Claim(ctx); e != nil || ok {
		t.Fatal("took live synchronous right", ok, e)
	}
	confirm := func(tx context.Context) error {
		if e := l.GuardReview(tx, 5, g); e != nil {
			return e
		}
		return l.ConfirmReview(tx, 5, g)
	}
	e := h.Within(ctx, func(tx context.Context) error {
		if e := confirm(tx); e != nil {
			return e
		}
		return sentinel
	})
	if e != sentinel {
		t.Fatal(e)
	}
	if yes, e := l.ReviewCommitted(ctx, 5, g, op); e != nil || yes {
		t.Fatal("false commit receipt", yes, e)
	}
	if e = h.Within(ctx, confirm); e != nil {
		t.Fatal(e)
	}
	intent.OperationID = "op2"
	g2 := begin()
	if g2 != 2 {
		t.Fatal(g2)
	}
	if yes, e := l.ReviewCommitted(ctx, 5, g, op); e != nil || !yes {
		t.Fatal("lost historical commit proof", yes, e)
	}
	if yes, e := l.ReviewCommitted(ctx, 5, g, intent.OperationID); e != nil || yes {
		t.Fatal("accepted wrong operation", yes, e)
	}
	if e = h.Within(ctx, func(tx context.Context) error { return l.GuardReview(tx, 5, g) }); !errors.Is(e, transaction.ErrConflict) {
		t.Fatal(e)
	}
	exec("UPDATE video_index_repairs SET sync_until=0,due_ms=0 WHERE kvid=5")
	if e = h.Within(ctx, func(tx context.Context) error { return l.ConfirmReview(tx, 5, g2) }); !errors.Is(e, transaction.ErrConflict) {
		t.Fatal("expired right", e)
	}
	c, ok, e := l.Claim(ctx)
	if e != nil || !ok || c.Generation != g2 || c.Token == "" || c.Attempts != 1 {
		t.Fatal(c, ok, e)
	}
	exec("UPDATE video_index_repairs SET due_ms=0")
	newer, ok, e := l.Claim(ctx)
	if e != nil || !ok || newer.Attempts != 2 || newer.Token == c.Token {
		t.Fatal(newer, ok, e)
	}
	if yes, e := l.Finish(ctx, c); yes || e != nil {
		t.Fatal("old worker settled new lease", yes, e)
	}
	if yes, e := l.Fail(ctx, newer, "fixture-secret"); !yes || e != nil {
		t.Fatal(yes, e)
	}
	list, e := l.Manual(ctx, 0)
	if e != nil || len(list) != 1 || list[0].Reason != "unknown" {
		t.Fatal(list, e)
	}
	if yes, e := l.Replay(ctx, 5); e != nil || !yes {
		t.Fatal(yes, e)
	}
	c, ok, e = l.Claim(ctx)
	if e != nil || !ok || c.Generation <= newer.Generation || c.Attempts != 1 {
		t.Fatal(c, e)
	}
	if yes, e := l.Finish(ctx, c); !yes || e != nil {
		t.Fatal(yes, e)
	}
	if e = l.Recheck(ctx, 5); e != nil {
		t.Fatal(e)
	}
	stats, e := l.Stats(ctx)
	if e != nil || stats.Waiting != 1 || stats.OldestWaiting.IsZero() {
		t.Fatal(stats, e)
	}
}
func TestSQLiteInventoryVisitsLiveArchiveAndCleanTombstones(t *testing.T) {
	h, l := fixture(t)
	ctx := t.Context()
	for _, q := range []string{`INSERT INTO videos VALUES(1,'{"videoId":7}'),(2,'{"videoId":7.5}'),(3,'{"videoId":"8"}')`, `INSERT INTO video_archives VALUES(9,'{}')`, `INSERT INTO video_index_repairs(kvid,generation,state) VALUES(11,1,'clean')`} {
		if _, e := h.db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	inv := Inventory{DB: h, Tx: h, Work: l}
	before, e := inv.Progress(ctx)
	if e != nil || before.Revision != 0 || before.Source != "videos" {
		t.Fatal(before, e)
	}
	for i, want := range []string{"videos", "removed-videos", "video-index-repairs"} {
		p, e := inv.Page(ctx)
		if e != nil || p.Source != want || !p.Advanced || p.Submitted != 1 || p.CycleComplete != (i == 2) || i == 0 && p.Invalid != 1 {
			t.Fatal(p, e)
		}
	}
	after, e := inv.Progress(ctx)
	if e != nil || after.Source != "videos" || after.Revision != 3 || after.AdvancedAt == nil {
		t.Fatal(after, e)
	}
	st, e := l.Stats(ctx)
	if e != nil || st.Waiting != 3 {
		t.Fatal(st, e)
	}
}
