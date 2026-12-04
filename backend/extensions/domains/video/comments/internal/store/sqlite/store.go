package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"regexp"
)

type Runner = interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type Database interface {
	Runner(context.Context) (Runner, error)
}
type Incoming interface{ IncomingBlockSourceV1() string }
type RuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}
type Policy interface {
	CompileContentText(RuleSet) (func(*string, *string) (bool, error), error)
	ForSession(context.Context, string, string) (RuleSet, error)
}

var sourceName = regexp.MustCompile("^[a-z][a-z0-9_]{0,62}$")

func export(name string) (string, error) {
	if !sourceName.MatchString(name) {
		return "", fmt.Errorf("invalid owner projection identifier")
	}
	return name, nil
}

type Store struct {
	DB       Database
	Tx       transaction.Transactor
	Blocking Policy
	Incoming Incoming
	Profiles ProfileSource
	Clock    clock.Source
	Observer telemetry.Observer
}
type ProfileSource interface{ PublicAuthorSourceV1() string }
