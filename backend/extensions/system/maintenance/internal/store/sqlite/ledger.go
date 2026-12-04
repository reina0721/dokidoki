// Package sqlite stores repair generations in the same file as the domain rows.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Joined interface{ RequireJoined(context.Context) error }
type Store struct {
	Database Database
	Boundary Joined
}

const Schema = `CREATE TABLE maintenance_checkpoints (
	id TEXT PRIMARY KEY, version INTEGER NOT NULL CHECK(version > 0), digest TEXT NOT NULL,
	fence INTEGER NOT NULL CHECK(fence > 0), owner TEXT NOT NULL,
	lease_until INTEGER NOT NULL, status TEXT NOT NULL CHECK(status IN ('running','complete')),
	phase INTEGER NOT NULL, cursor INTEGER NOT NULL, token BLOB,
	checked INTEGER NOT NULL, pending INTEGER NOT NULL, changed INTEGER NOT NULL, invalid INTEGER NOT NULL
) STRICT, WITHOUT ROWID`

// Both comparisons and renewals use the database clock at the time the SQL
// statement runs. Each native transaction uses the same runner as its domain page.
const now = `CAST(unixepoch('subsec') * 1000 AS INTEGER)`
const columns = `id,version,digest,fence,owner,lease_until,status,phase,cursor,token,checked,pending,changed,invalid`
const owns = `id=? AND version=? AND digest=? AND fence=? AND owner=? AND status='running'`

func read(row *sql.Row, r port.Repair) (*port.Lease, error) {
	var l port.Lease
	var ms int64
	p := &l.Progress
	err := row.Scan(&l.ID, &l.Version, &l.Digest, &l.Fence, &l.Owner, &ms, &l.Status, &p.Phase, &p.Cursor, &p.Token, &p.Checked, &p.Pending, &p.Changed, &p.Invalid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	p.Owner, p.Version = l.ID, l.Version
	l.LeaseUntil = time.UnixMilli(ms)
	if ms <= 0 {
		return nil, port.ErrRepairDefinition
	}
	if err := l.Validate(r); err != nil {
		return nil, err
	}
	return &l, nil
}

func (s Store) Read(ctx context.Context, r port.Repair) (*port.Lease, error) {
	db, err := s.Database.Runner(ctx)
	if err != nil {
		return nil, err
	}
	return read(db.QueryRowContext(ctx, `SELECT `+columns+` FROM maintenance_checkpoints WHERE id=?`, r.ID), r)
}

func (s Store) Claim(ctx context.Context, r port.Repair, owner string) (port.Lease, error) {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return port.Lease{}, err
	}
	db, err := s.Database.Runner(ctx)
	if err != nil {
		return port.Lease{}, err
	}
	// Begin with a write to serialize claimants even with deferred SQL transactions.
	row := db.QueryRowContext(ctx, `INSERT INTO maintenance_checkpoints (`+columns+`)
		VALUES (?,?,?,1,?,`+now+`+60000,'running',0,0,NULL,0,0,0,0)
		ON CONFLICT(id) DO NOTHING RETURNING `+columns, r.ID, r.Version, r.Definition, owner)
	l, err := read(row, r)
	if err != nil {
		return port.Lease{}, err
	}
	if l != nil {
		return *l, nil
	}
	prev, err := s.Read(ctx, r)
	if err != nil {
		return port.Lease{}, err
	}
	if prev == nil {
		return port.Lease{}, port.ErrBusy
	}
	p := port.Checkpoint{}
	if prev.Status == "running" && prev.Version == r.Version {
		p = prev.Progress
	}
	row = db.QueryRowContext(ctx, `UPDATE maintenance_checkpoints SET version=?,digest=?,fence=fence+1,owner=?,
		lease_until=`+now+`+60000,status='running',phase=?,cursor=?,token=?,checked=?,pending=?,changed=?,invalid=?
		WHERE id=? AND version=? AND digest=? AND fence=? AND owner=? AND status=?
		AND (status='complete' OR lease_until<=`+now+`) RETURNING `+columns,
		r.Version, r.Definition, owner, p.Phase, p.Cursor, p.Token, p.Checked, p.Pending, p.Changed, p.Invalid,
		prev.ID, prev.Version, prev.Digest, prev.Fence, prev.Owner, prev.Status)
	l, err = read(row, r)
	if err != nil {
		return port.Lease{}, err
	}
	if l == nil {
		return port.Lease{}, port.ErrBusy
	}
	return *l, nil
}

func (s Store) Advance(ctx context.Context, l port.Lease, page port.Page) error {
	if err := s.Boundary.RequireJoined(ctx); err != nil {
		return err
	}
	db, err := s.Database.Runner(ctx)
	if err != nil {
		return err
	}
	// A deferred read transaction cannot wait to upgrade its snapshot while
	// another connection holds the writer reservation (SQLITE_BUSY). Acquire
	// it before the owner reads its sources. This statement changes no rows
	// and fires no row triggers; the guarded update below publishes the page.
	if _, err := db.ExecContext(ctx, `UPDATE maintenance_checkpoints SET fence=fence WHERE 0`); err != nil {
		return err
	}
	p, done, err := page(ctx)
	if err != nil {
		return err
	}
	status, extend := "running", 60000
	if done {
		status, extend = "complete", 0
	}
	res, err := db.ExecContext(ctx, `UPDATE maintenance_checkpoints SET phase=?,cursor=?,token=?,checked=?,pending=?,changed=?,invalid=?,
		status=?,lease_until=`+now+`+? WHERE `+owns+` AND lease_until>`+now+` AND phase=? AND cursor=? AND token IS ?
 AND checked=? AND pending=? AND changed=? AND invalid=?`,
		p.Phase, p.Cursor, p.Token, p.Checked, p.Pending, p.Changed, p.Invalid, status, extend,
		l.ID, l.Version, l.Digest, l.Fence, l.Owner, l.Progress.Phase, l.Progress.Cursor, l.Progress.Token,
		l.Progress.Checked, l.Progress.Pending, l.Progress.Changed, l.Progress.Invalid)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return port.ErrLost
	}
	return nil
}

func (s Store) Release(ctx context.Context, l port.Lease) error {
	db, err := s.Database.Runner(ctx)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `UPDATE maintenance_checkpoints SET lease_until=`+now+` WHERE `+owns, l.ID, l.Version, l.Digest, l.Fence, l.Owner)
	return err
}
