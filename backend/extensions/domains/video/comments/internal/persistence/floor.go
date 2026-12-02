package persistence

import (
	"context"
	"errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const maxExactInteger = 1<<53 - 1

var errSequenceContended = errors.New("comment sequence initialized concurrently")

func (d Discussion) nextCommentIndex(tx context.Context, video string, id float64) (int64, error) {
	counters := d.DB.Database().Collection("sequence-values")
	key := "KVID-" + video
	var row struct {
		Value int64 `bson:"sequenceValue"`
	}
	err := counters.FindOneAndUpdate(tx, bson.M{"_id": key}, bson.M{"$inc": bson.M{"sequenceValue": 1}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&row)
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return row.Value, err
	}
	// A restored video may already have floors in either collection.
	var greatest int64
	for _, name := range []string{"video-comments", "removed-video-comments"} {
		var last struct {
			Floor int64 `bson:"commentIndex"`
		}
		err := d.DB.Database().Collection(name).FindOne(tx, bson.M{"videoId": id}, options.FindOne().SetSort(bson.M{"commentIndex": -1}).SetProjection(bson.M{"commentIndex": 1})).Decode(&last)
		if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
			return 0, err
		}
		greatest = max(greatest, last.Floor)
	}
	if greatest >= maxExactInteger {
		return 0, errors.New("comment floor exceeds supported range")
	}
	_, err = counters.InsertOne(tx, bson.M{"_id": key, "sequenceValue": greatest + 1})
	if mongo.IsDuplicateKeyError(err) {
		return 0, errSequenceContended
	}
	return greatest + 1, err
}
