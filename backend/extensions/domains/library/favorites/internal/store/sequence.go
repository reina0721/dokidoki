package store

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (s Store) next(ctx context.Context) (int64, error) {
	var counter struct {
		Number int64 `bson:"sequenceValue"`
	}
	match := bson.M{"_id": "favorites"}
	// A restored database can contain folders even when the sequence collection is missing.
	var last struct {
		ID int64 `bson:"favoritesId"`
	}
	if err := s.Database.Database().Collection("favorites").FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "favoritesId", Value: -1}}).SetProjection(bson.M{"favoritesId": 1})).Decode(&last); err != nil && err != mongo.ErrNoDocuments {
		return 0, err
	}
	increment := bson.M{"$add": bson.A{bson.M{"$max": bson.A{bson.M{"$ifNull": bson.A{"$sequenceValue", 0}}, last.ID}}, 1}}
	err := s.Database.Database().Collection("sequence-values").FindOneAndUpdate(ctx, match, bson.A{bson.M{"$set": bson.M{"sequenceValue": increment}}}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&counter)
	if err != nil {
		return 0, err
	}
	return counter.Number, nil
}
