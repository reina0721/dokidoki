package store

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Store struct {
	conn dbconn.Connection
	tx   transaction.Transactor
}

func New(conn dbconn.Connection, tx transaction.Transactor) Store { return Store{conn: conn, tx: tx} }
func (s Store) database() (*mongo.Database, error) {
	db := dbconn.Database(s.conn)
	if db == nil {
		return nil, errors.New("favorites database unavailable")
	}
	return db, nil
}
func (s Store) CreateFavorites(ctx context.Context, doc bson.M) (bson.M, error) {
	err := s.tx.Within(ctx, func(tx context.Context) error {
		db, err := s.database()
		if err != nil {
			return err
		}
		id, err := next(tx, db)
		if err != nil {
			return err
		}
		doc["favoritesId"] = id
		_, err = db.Collection("favorites").InsertOne(tx, doc)
		return err
	})
	return doc, err
}
func (s Store) ListFavorites(ctx context.Context, uid int64) ([]map[string]any, error) {
	fields := bson.M{"favoritesId": 1, "creator": 1, "editor": 1, "favoritesTitle": 1, "favoritesBio": 1, "favoritesCover": 1, "favoritesVisibility": 1, "favoritesCreateDateTime": 1}
	db, err := s.database()
	if err != nil {
		return nil, err
	}
	docs := dbconn.Adapters{}
	return docs.AggregateRows(ctx, docs.Documents(db, "favorites"), bson.A{bson.M{"$match": bson.M{"creator": uid}}, bson.M{"$project": fields}}, docs.SimpleCollation())
}
