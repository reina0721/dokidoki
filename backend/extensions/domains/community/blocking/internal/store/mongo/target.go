package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/list"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface{ Database() *mongo.Database }
type Profiles interface{ CommunityProfileSourceV1() string }

type Adapters interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
}
type Blocks struct {
	DB       Database
	Tx       transaction.Transactor
	Observer telemetry.Observer
	Profiles Profiles
	Tags     list.TagDocuments
	Adapters Adapters
}
