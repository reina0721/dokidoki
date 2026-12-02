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
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func RegisterProjections() (api.BlockList, api.Snapshots, error) {
	return persistence.BlockProjection{}, persistence.Snapshots{}, nil
}

type Database = persistence.Database
type Guard = httpapi.Guard
type Validator = httpapi.Validator
type Patterns = httpapi.Patterns
type JSON = httpapi.JSON

type Sequence = persistence.Sequence

type HTTPDeps struct {
	DB        Database
	Tx        transaction.Transactor
	Guard     Guard
	Validator Validator
	Patterns  Patterns
	JSON      JSON
}

func RegisterHTTP(out transport.Routes, deps HTTPDeps) error {
	return registerHTTP(SearchSettings{}, out, deps, nil, nil, nil)
}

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

func BindHTTP(cfg SearchSettings, out transport.Routes, db Database, tx transaction.Transactor, guard Guard, validator Validator, patterns Patterns, json JSON, observer telemetry.Observer) error {
	return BindSourcesHTTP(cfg, out, db, tx, guard, validator, patterns, json, observer, nil, nil)
}

func BindSourcesHTTP(cfg SearchSettings, out transport.Routes, db Database, tx transaction.Transactor, guard Guard, validator Validator, patterns Patterns, json JSON, observer telemetry.Observer, sequence Sequence, source clock.Source) error {
	return registerHTTP(cfg, out, HTTPDeps{DB: db, Tx: tx, Guard: guard, Validator: validator, Patterns: patterns, JSON: json}, observer, sequence, source)
}
func registerHTTP(cfg SearchSettings, out transport.Routes, deps HTTPDeps, observer telemetry.Observer, sequence Sequence, source clock.Source) error {
	store := persistence.Store{Clock: source, Sequence: persistence.SequenceFor(sequence), DB: deps.DB, Tx: deps.Tx, Observer: observer, SearchTimeout: cfg.Timeout}
	return (httpapi.Handler{Store: store, JSON: deps.JSON, Guard: deps.Guard, Validator: deps.Validator, Patterns: deps.Patterns}).Register(out)
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}

type SetupSink interface{ AddSetup(Setup) error }
type Indexes = persistence.Indexes

func RegisterSetup(out SetupSink, indexes Indexes) error {
	return out.AddSetup(Setup{ID: "video-tag", Order: 60, Ensure: persistence.EnsureIndexes(indexes)})
}
