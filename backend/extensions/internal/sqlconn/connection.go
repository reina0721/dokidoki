// Package sqlconn connects extension-private relational stores to their routed
// SQL database pool (SQLite or PostgreSQL) while enforcing single-owner transaction isolation.
package sqlconn

import (
	"context"
	"database/sql"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

var ErrUnavailable = errors.New("relational store connection is unavailable")

// Connection is an opaque handle to a consumer-scoped relational pool publication.
type Connection interface{ sqlConnection() }

type connection struct {
	owner   string
	storeID string
	driver  string
	read    func() *sql.DB
}

func (*connection) sqlConnection() {}

// NewScoped captures a pool publication bound to one extension owner and physical store ID.
func NewScoped(owner, storeID, driver string, read func() *sql.DB) Connection {
	return &connection{owner: owner, storeID: storeID, driver: driver, read: read}
}

// DB returns the active *sql.DB for conn, or nil when not yet initialized or released.
func DB(conn Connection) *sql.DB {
	c, ok := conn.(*connection)
	if !ok || c == nil || c.read == nil {
		return nil
	}
	return c.read()
}

// Driver returns the canonical dialect driver ("sqlite" or "postgresql") bound to conn.
func Driver(conn Connection) string {
	c, ok := conn.(*connection)
	if !ok || c == nil {
		return ""
	}
	return c.driver
}

// Owner returns the extension manifest ID that owns conn.
func Owner(conn Connection) string {
	c, ok := conn.(*connection)
	if !ok || c == nil {
		return ""
	}
	return c.owner
}

// StoreID returns the physical [store.<id>] bound to conn.
func StoreID(conn Connection) string {
	c, ok := conn.(*connection)
	if !ok || c == nil {
		return ""
	}
	return c.storeID
}

// Execer unifies *sql.DB and *sql.Tx for repositories operating inside or outside Within.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Executor returns the owner's active *sql.Tx if ctx carries one for conn's owner,
// returns ErrCrossOwnerTransaction if ctx carries a foreign extension's transaction,
// or returns conn's base *sql.DB otherwise.
func Executor(ctx context.Context, conn Connection) (Execer, error) {
	db := DB(conn)
	if db == nil {
		return nil, ErrUnavailable
	}
	owner := Owner(conn)
	handle, ok, err := transaction.HandleFrom(ctx, owner)
	if err != nil {
		return nil, err
	}
	if ok {
		if tx, valid := handle.(*sql.Tx); valid && tx != nil {
			return tx, nil
		}
	}
	return db, nil
}

// Independent returns a context detached from any foreign extension transaction marker.
func Independent(ctx context.Context) context.Context {
	return transaction.DetachOwner(ctx)
}

// Preparation declares one deterministic schema/index preparation step contributed to sqlstore.setup@1.
type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, Connection) error
}

// Preparations collects schema preparations during assembly.
type Preparations interface{ AddSetup(Preparation) error }
