package indexrepair

import (
	"context"
	"database/sql"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/indexstate"
	"time"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Ledger struct {
	DB       Database
	Boundary transaction.Boundary
	Cfg      indexstate.Settings
}

const maximumID int64 = 1<<53 - 1
const dbNow = "CAST(round(unixepoch('subsec')*1000) AS INTEGER)"

func valid(id int64) bool { return id > 0 && id <= maximumID }

var errID = errors.New("invalid video index repair identity")

func Schema() []string {
	return []string{`CREATE TABLE video_index_repairs(kvid INTEGER PRIMARY KEY,generation INTEGER NOT NULL CHECK(generation>0),state TEXT NOT NULL CHECK(state IN('waiting','running','manual','clean')),attempts INTEGER NOT NULL DEFAULT 0,token TEXT NOT NULL DEFAULT '',dirty INTEGER NOT NULL DEFAULT 0,due_ms INTEGER,waiting_ms INTEGER,reason TEXT NOT NULL DEFAULT '',finished_ms INTEGER,expected_identity TEXT,expected_revision INTEGER,actor_uuid TEXT,actor_uid INTEGER,review_change INTEGER,operation_id TEXT,target_publish INTEGER,target_title BLOB,target_description BLOB,target_category BLOB,target_tags BLOB,sync_until INTEGER) STRICT`, `CREATE TABLE video_index_review_receipts(kvid INTEGER NOT NULL,generation INTEGER NOT NULL,operation_id TEXT NOT NULL,PRIMARY KEY(kvid,generation)) STRICT`, `CREATE INDEX video_index_due ON video_index_repairs(state,due_ms,kvid)`, `CREATE TABLE video_index_inventory(slot INTEGER PRIMARY KEY CHECK(slot=1),source INTEGER NOT NULL,after_id REAL NOT NULL,high REAL NOT NULL,revision INTEGER NOT NULL,advanced_ms INTEGER NOT NULL) STRICT`}
}
func (l Ledger) LeaseDuration() time.Duration { return l.Cfg.Lease }
func (l Ledger) PrepareStorage(ctx context.Context) error {
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return e
	}
	rows, e := r.QueryContext(ctx, "SELECT w.generation,i.revision FROM video_index_repairs w LEFT JOIN video_index_inventory i ON i.slot=1 LIMIT 0")
	if e != nil {
		return e
	}
	return rows.Close()
}
func (l Ledger) Prepare(ctx context.Context) error { return l.PrepareStorage(ctx) }
func (l Ledger) BeginReview(ctx context.Context, id int64, intent api.ReviewIntent) (int64, error) {
	if e := l.Boundary.RequireJoined(ctx); e != nil {
		return 0, e
	}
	if !valid(id) || intent.OperationID == "" {
		return 0, errID
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return 0, e
	}
	var g int64
	q := `INSERT INTO video_index_repairs(kvid,generation,state,due_ms,waiting_ms,expected_identity,expected_revision,actor_uuid,actor_uid,review_change,operation_id,target_publish,target_title,target_description,target_category,target_tags,sync_until) VALUES(?,1,'waiting',` + dbNow + `+?,` + dbNow + `,?,?,?,?,?,?,?,?,?,?,?,` + dbNow + `+?) ON CONFLICT(kvid) DO UPDATE SET generation=generation+1,state='waiting',dirty=0,attempts=0,token='',reason='',due_ms=excluded.due_ms,waiting_ms=excluded.waiting_ms,expected_identity=excluded.expected_identity,expected_revision=excluded.expected_revision,actor_uuid=excluded.actor_uuid,actor_uid=excluded.actor_uid,review_change=excluded.review_change,operation_id=excluded.operation_id,target_publish=excluded.target_publish,target_title=excluded.target_title,target_description=excluded.target_description,target_category=excluded.target_category,target_tags=excluded.target_tags,sync_until=excluded.sync_until RETURNING generation`
	e = r.QueryRowContext(ctx, q, id, l.Cfg.Hold.Milliseconds(), intent.Identity, intent.Revision, intent.Actor, intent.UID, int(intent.Change), intent.OperationID, intent.Publish, []byte(intent.Source.Title), []byte(intent.Source.Description), []byte(intent.Source.Category), []byte(intent.Source.Tags), max(l.Cfg.Lease, l.Cfg.Hold).Milliseconds()).Scan(&g)
	return g, e
}

const clean = `state='clean',reason='',token='',due_ms=NULL,dirty=0,sync_until=NULL,finished_ms=` + dbNow

func (l Ledger) activeReview(ctx context.Context, id, g int64, fields string) error {
	if e := l.Boundary.RequireJoined(ctx); e != nil {
		return e
	}
	if !valid(id) || g < 1 {
		return errID
	}
	match, e := l.update(ctx, fields, "kvid=? AND generation=? AND state='waiting' AND dirty=0 AND sync_until>"+dbNow, id, g)
	if e != nil {
		return e
	}
	if !match {
		return transaction.ErrConflict
	}
	return nil
}
func (l Ledger) GuardReview(ctx context.Context, id, g int64) error {
	return l.activeReview(ctx, id, g, "generation=generation")
}
func (l Ledger) ConfirmReview(ctx context.Context, id, g int64) error {
	if e := l.activeReview(ctx, id, g, clean); e != nil {
		return e
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return e
	}
	_, e = r.ExecContext(ctx, "INSERT INTO video_index_review_receipts(kvid,generation,operation_id) SELECT kvid,generation,operation_id FROM video_index_repairs WHERE kvid=? AND generation=?", id, g)
	return e
}
func (l Ledger) update(ctx context.Context, fields, where string, args ...any) (bool, error) {
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return false, e
	}
	res, e := r.ExecContext(ctx, "UPDATE video_index_repairs SET "+fields+" WHERE "+where, args...)
	if e != nil {
		return false, e
	}
	n, e := res.RowsAffected()
	return n == 1, e
}
func (l Ledger) Enroll(ctx context.Context, id int64) error {
	if !valid(id) {
		return errID
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return e
	}
	_, e = r.ExecContext(ctx, `INSERT INTO video_index_repairs(kvid,generation,state,due_ms,waiting_ms) VALUES(?,1,'waiting',`+dbNow+`,`+dbNow+`) ON CONFLICT(kvid) DO UPDATE SET generation=generation+1,state='waiting',dirty=0,attempts=0,token='',reason='',due_ms=excluded.due_ms,waiting_ms=excluded.waiting_ms WHERE state='clean'`, id)
	return e
}
func (l Ledger) Recheck(ctx context.Context, id int64) error {
	if !valid(id) {
		return errID
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return e
	}
	// A newer waiting review keeps its hold, deadline and generation, but cannot
	// settle clean after a late external effect. A running claim loses its token.
	_, e = r.ExecContext(ctx, `INSERT INTO video_index_repairs(kvid,generation,state,due_ms,waiting_ms,dirty) VALUES(?,1,'waiting',`+dbNow+`+?,`+dbNow+`,1) ON CONFLICT(kvid) DO UPDATE SET generation=generation+(state<>'waiting'),dirty=1,attempts=CASE WHEN state='clean' THEN 0 ELSE attempts END,token='',reason=CASE WHEN state='waiting' THEN reason ELSE '' END,due_ms=CASE WHEN state='waiting' THEN due_ms ELSE excluded.due_ms END,waiting_ms=CASE WHEN state='waiting' THEN waiting_ms ELSE excluded.waiting_ms END,state='waiting' WHERE state<>'manual'`, id, l.Cfg.Hold.Milliseconds())
	return e
}
func (l Ledger) Replay(ctx context.Context, id int64) (bool, error) {
	if !valid(id) {
		return false, errID
	}
	return l.update(ctx, "state='waiting',generation=generation+1,reason='',attempts=0,due_ms="+dbNow+",waiting_ms="+dbNow+",token=''", "kvid=? AND state='manual'", id)
}
func (l Ledger) Fence(ctx context.Context, id int64) error {
	if !valid(id) {
		return errID
	}
	if e := l.Boundary.RequireJoined(ctx); e != nil {
		return e
	}
	matched, e := l.update(ctx, "generation=generation", "kvid=?", id)
	if e != nil {
		return e
	}
	if !matched {
		return transaction.ErrConflict
	}
	return nil
}

func (l Ledger) ReviewCommitted(ctx context.Context, id, g int64, op string) (bool, error) {
	if !valid(id) || g < 1 || op == "" {
		return false, errID
	}
	r, e := l.DB.Runner(ctx)
	if e != nil {
		return false, e
	}
	var yes bool
	e = r.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM video_index_review_receipts WHERE kvid=? AND generation=? AND operation_id=?)", id, g, op).Scan(&yes)
	return yes, e
}
