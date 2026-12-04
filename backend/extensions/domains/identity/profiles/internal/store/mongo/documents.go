package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Documents interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
	SimpleCollation() *options.AggregateOptionsBuilder
}
