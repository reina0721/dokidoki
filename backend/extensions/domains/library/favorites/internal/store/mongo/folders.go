package store

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Database interface{ Database() *mongo.Database }
type Documents interface {
	Documents(*mongo.Database, string, ...options.Lister[options.CollectionOptions]) *mongo.Collection
	AggregateRows(context.Context, *mongo.Collection, bson.A, ...options.Lister[options.AggregateOptions]) ([]map[string]any, error)
	SimpleCollation() *options.AggregateOptionsBuilder
}
type Joined interface{ RequireJoined(context.Context) error }

type Store struct {
	Boundary Joined
	Database Database
	Docs     Documents
	Tx       transaction.Transactor
}

func (s Store) CreateFavorites(ctx context.Context, doc bson.M) (bson.M, error) {
	err := s.Tx.Within(ctx, func(tx context.Context) error {
		if err := s.Boundary.RequireJoined(tx); err != nil {
			return err
		}
		id, err := s.next(tx)
		if err != nil {
			return err
		}
		doc["favoritesId"] = id
		_, err = s.Database.Database().Collection("favorites").InsertOne(tx, doc)
		return err
	})
	return doc, err
}
func (s Store) ListFavorites(ctx context.Context, uid int64) ([]map[string]any, error) {
	fields := bson.M{"favoritesId": 1, "creator": 1, "editor": 1, "favoritesTitle": 1, "favoritesBio": 1, "favoritesCover": 1, "favoritesVisibility": 1, "favoritesCreateDateTime": 1}
	return s.Docs.AggregateRows(ctx, s.Docs.Documents(s.Database.Database(), "favorites"), bson.A{bson.M{"$match": bson.M{"creator": uid}}, bson.M{"$project": fields}}, s.Docs.SimpleCollation())
}
