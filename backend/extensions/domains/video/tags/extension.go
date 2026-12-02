package tags

import (
	"context"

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

type HTTPDeps struct {
	DB        Database
	Tx        transaction.Transactor
	Guard     Guard
	Validator Validator
	Patterns  Patterns
	JSON      JSON
}

func RegisterHTTP(out transport.Routes, deps HTTPDeps) error {
	store := persistence.Store{DB: deps.DB, Tx: deps.Tx}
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
