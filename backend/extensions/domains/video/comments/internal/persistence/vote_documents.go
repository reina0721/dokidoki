package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (d Discussion) updateVoteDocuments(tx context.Context, db *mongo.Database, own bson.M, canonical string, video, uid int64, uuid string, down, active bool) (bool, error) {
	target, opposite := db.Collection("video-comment-upvotes"), db.Collection("video-comment-downvotes")
	if down {
		target, opposite = opposite, target
	}
	var previous struct {
		ID any `bson:"_id"`
	}
	err := target.FindOne(tx, own, options.FindOne().SetProjection(bson.M{"_id": 1})).Decode(&previous)
	hadVote := err == nil
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return false, err
	}
	now := clock.Now(d.Clock).UnixMilli()
	retire := bson.M{"$set": bson.M{"invalidFlag": true, "editDateTime": now}}
	if _, err = target.UpdateMany(tx, own, retire); err != nil {
		return false, err
	}
	if active {
		if _, err = opposite.UpdateMany(tx, own, retire); err != nil {
			return false, err
		}
		if hadVote {
			_, err = target.UpdateOne(tx, bson.M{"_id": previous.ID}, bson.M{"$set": bson.M{"commentId": canonical, "invalidFlag": false, "editDateTime": now}})
		} else {
			_, err = target.InsertOne(tx, bson.M{"videoId": video, "commentId": canonical, "uid": uid, "UUID": uuid, "invalidFlag": false, "deleteFlag": false, "editDateTime": now, "__v": 0})
		}
		if err != nil {
			return false, err
		}
	}
	return active != hadVote, nil
}
