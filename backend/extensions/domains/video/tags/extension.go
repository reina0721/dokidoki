package tags

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/catalog"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/httpapi"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/internal/persistence"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type ProjectionOutputs struct {
	BlockList api.BlockList
	Snapshots api.Snapshots
}

func BindProjections() (result ProjectionOutputs, bindErr error) {
	return ProjectionOutputs{BlockList: persistence.BlockProjection{}, Snapshots: persistence.Snapshots{}}, nil
}

func RegisterProjections() (api.BlockList, api.Snapshots, error) {
	out, err := BindProjections()
	return out.BlockList, out.Snapshots, err
}

type Database = persistence.Database
type Guard = httpapi.Guard
type Validator = httpapi.Validator
type Patterns = httpapi.Patterns
type JSON = httpapi.JSON

type Sequence = persistence.Sequence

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

type HTTPInputs struct {
	Settings     SearchSettings
	Routes       transport.Routes
	Database     Database
	Transactions transaction.Transactor
	Guard        Guard
	Validation   Validator
	Patterns     Patterns
	JSON         JSON
	Observer     telemetry.Observer
	Sequence     Sequence
	Clock        clock.Source
}

func BindSourcesHTTP(in HTTPInputs) error {
	store := persistence.Store{Clock: in.Clock, Sequence: persistence.SequenceFor(in.Sequence), DB: in.Database, Tx: in.Transactions, Observer: in.Observer, SearchTimeout: in.Settings.Timeout}
	return (httpapi.Handler{Catalog: catalog.Catalog{Store: store, Patterns: in.Patterns}, JSON: in.JSON, Guard: in.Guard, Validator: in.Validation}).Register(in.Routes)
}

type Setup = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, *mongo.Database) error
}

type SetupSink interface{ AddSetup(Setup) error }
type Indexes = persistence.Indexes

type SetupInputs struct {
	Setups  SetupSink
	Indexes Indexes
}

func RegisterSetup(in SetupInputs) error {
	return in.Setups.AddSetup(Setup{ID: "video-tag", Order: 60, Ensure: persistence.EnsureIndexes(in.Indexes)})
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
	return BindSourcesHTTP(HTTPInputs{
		Routes:       out,
		Database:     deps.DB,
		Transactions: deps.Tx,
		Guard:        deps.Guard,
		Validation:   deps.Validator,
		Patterns:     deps.Patterns,
		JSON:         deps.JSON,
	})
}

func BindHTTP(cfg SearchSettings, out transport.Routes, db Database, tx transaction.Transactor, guard Guard, validator Validator, patterns Patterns, json JSON, observer telemetry.Observer) error {
	return BindSourcesHTTP(HTTPInputs{
		Settings:     cfg,
		Routes:       out,
		Database:     db,
		Transactions: tx,
		Guard:        guard,
		Validation:   validator,
		Patterns:     patterns,
		JSON:         json,
		Observer:     observer,
	})
}
