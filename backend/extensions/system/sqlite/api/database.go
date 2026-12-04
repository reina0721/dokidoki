// Package api describes the native, SQL-only facets consumed by selected adapters.
package api

import (
	"context"
	"database/sql"
)

// Runner is implemented by database/sql pools and by their active transactions.
type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type Database interface {
	Runner(context.Context) (Runner, error)
}

// Setup is one immutable schema migration. Add a new ID for a subsequent step.
type Setup = struct {
	ID         string
	Version    int
	Statements []string
}

type Setups interface{ AddSetup(Setup) error }
