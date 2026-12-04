package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	_ "modernc.org/sqlite"
)

type connection struct{ db *sql.DB }
type txKey struct{}

func (d connection) Runner(ctx context.Context) (Runner, error) {
	if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
		return tx, nil
	}
	return d.db, nil
}
func (d connection) AddSetup(m Setup) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, stmt := range m.Statements {
		if _, err := tx.Exec(stmt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type fixtureClock struct{ time.Time }

func (c *fixtureClock) Now() time.Time { return c.Time }

func TestSQLiteAuditFactsCannotBeReplaced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.db")
	write, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer write.Close()
	if err := Schema(connection{write}); err != nil {
		t.Fatal(err)
	}
	read, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	now := &fixtureClock{time.Now().UTC().Add(-10 * 24 * time.Hour).Truncate(time.Millisecond)}
	d := Destination{Config: Settings{"operator", 1}, DB: connection{write}, Clock: now}
	ctx := t.Context()
	id, err := d.Prepare(ctx)
	if err != nil || id.Logical != "operator" || !strings.HasPrefix(id.Physical, "sqlite.") || !id.Explicit {
		t.Fatal(id, err)
	}
	if !errors.Is(d.RequireJoined(ctx), transaction.ErrNotJoined) {
		t.Fatal("accepted unjoined write")
	}
	f := audit.Fact{ID: strings.Repeat("a", 32), CorrelationID: strings.Repeat("b", 32), Action: "secrets.read", Outcome: "succeeded", OccurredAt: now.Time.Add(-28 * 24 * time.Hour)}
	tx, err := write.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	work := context.WithValue(ctx, txKey{}, tx)
	if err := d.RequireJoined(work); err != nil {
		t.Fatal(err)
	}
	if err := d.Append(work, f); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var n int
		if err := read.QueryRowContext(ctx, "SELECT count(*) FROM audit_facts").Scan(&n); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	count(0)
	if err := d.Append(ctx, f); err != nil {
		t.Fatal(err)
	}
	count(1)
	expired := f
	f.ID = strings.Repeat("c", 32)
	now.Time = time.Now().UTC().Add(303 * time.Microsecond)
	if err := d.Append(ctx, f); err != nil {
		t.Fatal(err)
	}
	want := now.Time.Truncate(time.Millisecond)
	now.Time = now.Time.Add(2 * time.Hour)
	f.OccurredAt = now.Time
	if err := d.Append(ctx, f); err != nil {
		t.Fatal(err)
	}
	var confirmed, expires int64
	if err := read.QueryRowContext(ctx, "SELECT confirmed_at,expires_at FROM audit_facts WHERE id=?", f.ID).Scan(&confirmed, &expires); err != nil || confirmed != want.UnixMilli() || expires != want.AddDate(0, 0, 1).UnixMilli() {
		t.Fatal("retry changed confirmation or expiry", confirmed, expires, err)
	}
	changed := f
	changed.Outcome = "denied"
	if !errors.Is(d.Append(ctx, changed), audit.ErrFactConflict) {
		t.Fatal("conflicting facts accepted")
	}
	for _, stmt := range []string{"DELETE FROM audit_facts WHERE id=?", "UPDATE audit_facts SET action='changed' WHERE id=?", "INSERT OR REPLACE INTO audit_facts SELECT * FROM audit_facts WHERE id=?"} {
		if _, err := write.ExecContext(ctx, stmt, f.ID); err == nil {
			t.Fatal("writer mutated an unexpired fact", stmt)
		}
	}
	if _, err := read.ExecContext(ctx, "DELETE FROM audit_facts WHERE id=?", expired.ID); err == nil {
		t.Fatal("read-only authorization did not hold")
	}
	if err := d.Expire(ctx); err != nil {
		t.Fatal(err)
	}
	count(1)
	if err := read.QueryRowContext(ctx, "SELECT confirmed_at FROM audit_facts WHERE id=?", expired.ID).Scan(&confirmed); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("expired fact survived", err)
	}
	if _, err := write.ExecContext(ctx, "DROP TRIGGER audit_no_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Prepare(ctx); err == nil {
		t.Fatal("unprotected audit table published")
	}
}
