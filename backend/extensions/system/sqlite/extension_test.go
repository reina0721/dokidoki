package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite"
	"github.com/reina0721/dokidoki/backend/extensions/system/sqlite/api"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type units []host.Unit

func (u *units) Add(unit host.Unit) error { *u = append(*u, unit); return nil }

func TestSQLiteFileLifecycleAndTransactionBoundary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persist ?#.db")
	migration := api.Setup{ID: "records", Version: 1, Statements: []string{`CREATE TABLE records(id INTEGER PRIMARY KEY, value TEXT UNIQUE NOT NULL)`}}
	open := func(mode string, m api.Setup) (sqlite.Outputs, *host.App, error) {
		t.Helper()
		setups := sqlite.NewSetups()
		if err := setups.AddSetup(m); err != nil {
			t.Fatal(err)
		}
		if err := setups.AddSetup(m); err == nil {
			t.Fatal("duplicate migration accepted")
		}
		var out units
		bound, err := sqlite.Bind(sqlite.Inputs{Units: &out, Settings: sqlite.Settings{Path: path, Mode: mode}, Setups: setups})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := bound.Database.Runner(t.Context()); err == nil {
			t.Fatal("published before start")
		}
		app, err := host.New(host.Plan{Units: out}, host.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := app.Start(t.Context()); err != nil {
			return bound, app, err
		}
		t.Cleanup(func() {
			if err := app.Stop(context.Background()); err != nil {
				t.Error(err)
			}
		})
		if err := setups.AddSetup(api.Setup{ID: "late", Version: 1, Statements: []string{"SELECT 1"}}); err == nil {
			t.Fatal("late migration accepted")
		}
		return bound, app, nil
	}
	writer, app, err := open("writer", migration)
	if err != nil {
		t.Fatal(err)
	}
	reader, _, err := open("reader", migration)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Writable(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := reader.Writable(t.Context()); err == nil {
		t.Fatal("read-only writer readiness")
	}
	read, err := reader.Database.Runner(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	count := func(want int) {
		t.Helper()
		var n int
		if err := read.QueryRowContext(t.Context(), `SELECT count(*) FROM records`).Scan(&n); err != nil || n != want {
			t.Fatalf("reader saw %d records, want %d: %v", n, want, err)
		}
	}
	if _, err := read.ExecContext(t.Context(), `INSERT INTO records VALUES(5,'denied')`); err == nil {
		t.Fatal("reader changed durable data")
	}
	if err := writer.Boundary.RequireJoined(t.Context()); !errors.Is(err, transaction.ErrNotJoined) {
		t.Fatal(err)
	}
	sentinel := errors.New("abort work")
	var expired context.Context
	err = writer.Transactor.Within(t.Context(), func(tx context.Context) error {
		expired = tx
		if v, err := writer.Boundary.View(tx); v != transaction.Active || err != nil {
			t.Fatal(v, err)
		}
		if err := writer.Boundary.RequireJoined(tx); err != nil {
			t.Fatal(err)
		}
		if _, err := reader.Database.Runner(tx); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal("foreign read", err)
		}
		if err := reader.Transactor.Within(tx, func(context.Context) error { t.Fatal("foreign callback ran"); return nil }); !errors.Is(err, transaction.ErrForeignOwner) {
			t.Fatal(err)
		}
		if err := writer.Boundary.OwnCommit(tx, func(context.Context) error { t.Fatal("nested independent commit ran"); return nil }); !errors.Is(err, transaction.ErrAlreadyJoined) {
			t.Fatal(err)
		}
		return writer.Transactor.Within(tx, func(inner context.Context) error {
			if inner != tx {
				t.Fatal("lost caller scope")
			}
			r, err := writer.Database.Runner(inner)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.ExecContext(inner, `INSERT INTO records VALUES(1,'first')`); err != nil {
				t.Fatal(err)
			}
			count(0)
			return sentinel
		})
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	if _, err := writer.Database.Runner(expired); !errors.Is(err, transaction.ErrScopeEnded) {
		t.Fatal(err)
	}
	count(0)
	write := func(ctx context.Context) error {
		r, err := writer.Database.Runner(ctx)
		if err != nil {
			return err
		}
		_, err = r.ExecContext(ctx, `INSERT INTO records VALUES(1,'first')`)
		return err
	}
	if err := writer.Boundary.OwnCommit(t.Context(), write); err != nil {
		t.Fatal(err)
	}
	if err := writer.Transactor.Within(t.Context(), write); !errors.Is(err, transaction.ErrUnique) {
		t.Fatal("unique violation", err)
	}
	count(1)
	second, _, err := open("writer", migration)
	if err != nil {
		t.Fatal(err)
	}
	err = writer.Transactor.Within(t.Context(), func(tx context.Context) error {
		r, err := writer.Database.Runner(tx)
		if err != nil {
			return err
		}
		if _, err = r.ExecContext(tx, "INSERT INTO records VALUES(2,'hold')"); err != nil {
			return err
		}
		err = second.Transactor.Within(t.Context(), func(competing context.Context) error {
			other, e := second.Database.Runner(competing)
			if e != nil {
				return e
			}
			if _, e = other.ExecContext(competing, "PRAGMA busy_timeout=1"); e != nil {
				return e
			}
			_, e = other.ExecContext(competing, "INSERT INTO records VALUES(3,'contender')")
			return e
		})
		if !errors.Is(err, transaction.ErrConflict) || errors.Is(err, transaction.ErrCommitUnknown) {
			t.Fatal("writer conflict", err)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	count(1)
	cancelled, cancel := context.WithCancel(t.Context())
	err = second.Transactor.Within(cancelled, func(tx context.Context) error {
		r, err := second.Database.Runner(tx)
		if err != nil {
			return err
		}
		_, err = r.ExecContext(tx, `INSERT INTO records VALUES(2,'cancel')`)
		cancel()
		return err
	})
	if !errors.Is(err, context.Canceled) || errors.Is(err, transaction.ErrCommitUnknown) {
		t.Fatal(err)
	}
	count(1)
	bad := api.Setup{ID: migration.ID, Version: migration.Version, Statements: []string{`CREATE TABLE records(x INTEGER)`}}
	rejected, _, err := open("writer", bad)
	if err == nil {
		t.Fatal("changed migration accepted")
	}
	if _, err := rejected.Database.Runner(t.Context()); err == nil {
		t.Fatal("failed startup published a connection")
	}
	first := migration
	first.ID = "broken"
	first.Statements = []string{`CREATE TABLE partial(x)`, `INVALID STATEMENT`}
	_, _, err = open("writer", first)
	if err == nil {
		t.Fatal("invalid schema accepted")
	}
	var partial int
	if err := read.QueryRowContext(t.Context(), `SELECT count(*) FROM sqlite_schema WHERE name='partial'`).Scan(&partial); err != nil || partial != 0 {
		t.Fatal("failed migration leaked", partial, err)
	}
	started := make(chan struct{})
	finished := make(chan error, 1)
	go func() {
		finished <- writer.Transactor.Within(t.Context(), func(tx context.Context) error {
			r, err := writer.Database.Runner(tx)
			if err != nil {
				return err
			}
			if _, err := r.ExecContext(tx, "INSERT INTO records VALUES(2,'interrupted')"); err != nil {
				return err
			}
			close(started)
			<-tx.Done()
			return tx.Err()
		})
	}()
	select {
	case <-started:
	case err := <-finished:
		t.Fatal("transaction failed to start", err)
	case <-time.After(5 * time.Second):
		t.Fatal("transaction did not start")
	}
	if err := app.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal("interrupted transaction", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown left a transaction running")
	}
	if _, err := writer.Database.Runner(t.Context()); err == nil {
		t.Fatal("closed handle still published")
	}
	if err := writer.Writable(t.Context()); err == nil {
		t.Fatal("closed host ready")
	}
	count(1)
}
