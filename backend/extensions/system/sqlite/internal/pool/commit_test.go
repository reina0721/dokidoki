package pool

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"modernc.org/sqlite"
)

// This connector delegates to the actual file driver, losing the first
// acknowledgement after SQLite has durably committed the transaction.
type lostAck struct {
	path   string
	cancel context.CancelFunc
}

func (c *lostAck) Driver() driver.Driver { return &sqlite.Driver{} }
func (c *lostAck) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Driver().Open(c.path)
	if err != nil {
		return nil, err
	}
	return &ackConn{Conn: conn, owner: c}, nil
}

type ackConn struct {
	driver.Conn
	owner *lostAck
}

func (c *ackConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &ackTx{Tx: tx, owner: c.owner}, nil
}

type ackTx struct {
	driver.Tx
	owner *lostAck
}

func (tx *ackTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	tx.owner.cancel()
	return errors.Join(driver.ErrBadConn, context.Canceled)
}

func TestUnconfirmedSQLiteCommitIsDurable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "confirm.db")
	observer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	if _, err := observer.ExecContext(t.Context(), `CREATE TABLE intents(id TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	db := sql.OpenDB(&lostAck{path, cancel})
	defer db.Close()
	p := new(Pool)
	p.ready.Store(&connection{DB: db, lifetime: t.Context()})
	attempts := 0
	err = p.OwnCommit(ctx, func(tx context.Context) error {
		attempts++
		r, err := p.Runner(tx)
		if err != nil {
			return err
		}
		_, err = r.ExecContext(tx, `INSERT INTO intents VALUES('once')`)
		return err
	})
	if !errors.Is(err, transaction.ErrCommitUnknown) || ctx.Err() != context.Canceled || attempts != 1 {
		t.Fatal(err, attempts)
	}
	var n int
	if err := observer.QueryRowContext(t.Context(), `SELECT count(*) FROM intents WHERE id='once'`).Scan(&n); err != nil || n != 1 {
		t.Fatal("independent confirmation", n, err)
	}
}
