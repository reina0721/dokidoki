//go:build !dokidoki_independent_store

package tags

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/persistence"
)

type Database = persistence.Database
type Guard = httpapi.Guard
type Validator = httpapi.Validator
type Patterns = httpapi.Patterns
type JSON = httpapi.JSON

type SearchSettings struct{ Timeout time.Duration }

func LoadSearch(ctx context.Context, section config.Section) (SearchSettings, error) {
	if err := ctx.Err(); err != nil {
		return SearchSettings{}, err
	}
	const key = "TAG_SEARCH_QUERY_TIMEOUT"
	raw, _ := section.Lookup(key)
	if raw == "" {
		return SearchSettings{}, nil
	}
	limit, err := time.ParseDuration(raw)
	if err != nil || limit <= 0 {
		return SearchSettings{}, &config.FieldError{Field: key}
	}
	return SearchSettings{Timeout: limit}, nil
}

// These registration signatures are used by applications built before clock and entropy injection.
type HTTPDeps struct {
	DB        Database
	Tx        transaction.Transactor
	Guard     Guard
	Validator Validator
	Patterns  Patterns
	JSON      JSON
}

func RegisterHTTP(out transport.Routes, deps HTTPDeps) error {
	return BindHTTP(SearchSettings{}, out, deps.DB, deps.Tx, deps.Guard, deps.Validator, deps.Patterns, deps.JSON, nil)
}

func BindHTTP(cfg SearchSettings, out transport.Routes, db Database, tx transaction.Transactor, guard Guard, validator Validator, patterns Patterns, json JSON, observer telemetry.Observer) error {
	return RegisterStoreHTTP(RouteInputs{
		Routes: out, Repository: persistence.Store{DB: db, Tx: tx, Observer: observer, SearchTimeout: cfg.Timeout}, Guard: guard, Validation: validator, Patterns: patterns, JSON: json,
	})
}

type NativeInputs struct {
	Settings     SearchSettings
	Database     Database
	Transactions transaction.Transactor
	Observer     telemetry.Observer
	Clock        clock.Source
}

func BindRepository(in NativeInputs) (result Repository, err error) {
	return persistence.Store{Clock: in.Clock, DB: in.Database, Tx: in.Transactions, Observer: in.Observer, SearchTimeout: in.Settings.Timeout}, nil
}
func BindSnapshots() (result api.Snapshots, err error) { return persistence.Snapshots{}, nil }
