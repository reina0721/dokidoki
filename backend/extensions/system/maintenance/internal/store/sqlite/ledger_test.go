package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/maintenance"
	sqlite "modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

type connection struct{ tx *sql.Tx }

func (c connection) Runner(context.Context) (Runner, error) { return c.tx, nil }

func (c connection) RequireJoined(context.Context) error {
	if c.tx == nil {
		return sql.ErrTxDone
	}
	return nil
}

func pageResult(p port.Checkpoint, done bool) port.Page {
	return func(context.Context) (port.Checkpoint, bool, error) { return p, done, nil }
}

// Each callback runs on a real file transaction. A rejected checkpoint must
// roll back the preceding business write made with that same connection.
func TestSQLiteCheckpointTakeoverRollsBackStalePage(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "checkpoint.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, ddl := range []string{Schema, `CREATE TABLE work (page INTEGER PRIMARY KEY)`} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	within := func(fn func(Store, *sql.Tx) error) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		c := connection{tx}
		if err := fn(Store{Database: c, Boundary: c}, tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	repair, err := port.NewRepair("accounts.uid", 1, strings.Repeat("a", 64), func(p port.Checkpoint) bool { return p.Phase <= 2 }, func(_ context.Context, p port.Checkpoint, _ port.Batch) (port.Checkpoint, bool, error) {
		return p, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	claim := func(owner string) (out port.Lease, err error) {
		err = within(func(s Store, _ *sql.Tx) error { var err error; out, err = s.Claim(ctx, repair, owner); return err })
		return out, err
	}
	stale, err := claim("first")
	if err != nil || stale.Fence != 1 {
		t.Fatalf("first claim %+v: %v", stale, err)
	}
	if _, err := claim("second"); !errors.Is(err, port.ErrBusy) {
		t.Fatalf("live claim %v", err)
	}
	page := stale.Progress
	page.Phase, page.Cursor, page.Token, page.Checked = 1, 5, []byte{0, 255}, 1
	if err := within(func(s Store, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO work VALUES (1)`); err != nil {
			return err
		}
		return s.Advance(ctx, stale, pageResult(page, false))
	}); err != nil {
		t.Fatal(err)
	}
	changedCounts := stale
	changedCounts.Progress = page
	changedCounts.Progress.Checked++
	err = within(func(s Store, _ *sql.Tx) error { return s.Advance(ctx, changedCounts, pageResult(page, true)) })
	if !errors.Is(err, port.ErrLost) {
		t.Fatalf("stale counts: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE maintenance_checkpoints SET lease_until=1 WHERE id='accounts.uid'`); err != nil {
		t.Fatal(err)
	}
	fresh, err := claim("second")
	if err != nil || fresh.Fence != 2 || fresh.Progress.Cursor != 5 || !bytes.Equal(fresh.Progress.Token, page.Token) {
		t.Fatalf("resumed %+v: %v", fresh, err)
	}
	stale.Progress = page
	page.Phase, page.Checked = 2, 2
	err = within(func(s Store, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO work VALUES (2)`); err != nil {
			return err
		}
		return s.Advance(ctx, stale, pageResult(page, true))
	})
	if !errors.Is(err, port.ErrLost) {
		t.Fatalf("late writer: %v", err)
	}
	if err := within(func(s Store, _ *sql.Tx) error { return s.Release(ctx, stale) }); err != nil {
		t.Fatal(err)
	}
	if _, err := claim("third"); !errors.Is(err, port.ErrBusy) {
		t.Fatalf("late release cleared current lease: %v", err)
	}
	// The INSERT for page 2 succeeds only if the stale page was rolled back.
	err = within(func(s Store, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO work VALUES (2)`); err != nil {
			return err
		}
		return s.Advance(ctx, fresh, pageResult(page, true))
	})
	if err != nil {
		t.Fatal(err)
	}
	repair.Definition = strings.Repeat("b", 64)
	if _, err := claim("third"); !errors.Is(err, port.ErrRepairDefinition) {
		t.Fatalf("same-version definition drift: %v", err)
	}
	repair.Version++
	newVersion, err := claim("third")
	if err != nil || newVersion.Fence != 3 || newVersion.Progress.Cursor != 0 || newVersion.Progress.Checked != 0 {
		t.Fatalf("new version %+v: %v", newVersion, err)
	}
	repair.Version--
	if _, err := claim("older"); !errors.Is(err, port.ErrRepairDefinition) {
		t.Fatalf("downgrade: %v", err)
	}
}

func TestSQLitePageHoldsWriterReservationBeforeReadingDomainRows(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "pages.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	second, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, stmt := range []string{"PRAGMA journal_mode=WAL", Schema, "CREATE TABLE work (id INTEGER PRIMARY KEY)"} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	r, err := port.NewRepair("fixture.page", 1, strings.Repeat("a", 64), func(port.Checkpoint) bool { return true }, func(_ context.Context, p port.Checkpoint, _ port.Batch) (port.Checkpoint, bool, error) {
		return p, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	claim, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := connection{claim}
	lease, err := (Store{Database: c, Boundary: c}).Claim(ctx, r, "owner")
	if err != nil {
		claim.Rollback()
		t.Fatal(err)
	}
	if err := claim.Commit(); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	c = connection{tx}
	err = (Store{Database: c, Boundary: c}).Advance(ctx, lease, func(ctx context.Context) (port.Checkpoint, bool, error) {
		p := lease.Progress
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM work").Scan(&count); err != nil {
			return p, false, err
		}
		// A concurrent process may acquire a read snapshot but cannot get the
		// writer reservation between this owner's read and mutation.
		_, err := second.ExecContext(ctx, "INSERT INTO work(id) VALUES (2)")
		var native *sqlite.Error
		if !errors.As(err, &native) || native.Code()&255 != lib.SQLITE_BUSY {
			t.Fatalf("other writer: %v", err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO work(id) VALUES (1)"); err != nil {
			return p, false, err
		}
		p.Checked, p.Pending, p.Changed = 1, 1, 1
		return p, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM work").Scan(&n); err != nil || n != 1 {
		t.Fatalf("committed rows %d: %v", n, err)
	}
}
