package persistence

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func activeVoteCounts(tx context.Context, db *mongo.Database, active bson.M) (bson.M, error) {
	up, err := db.Collection("video-comment-upvotes").CountDocuments(tx, active)
	if err != nil {
		return nil, err
	}
	down, err := db.Collection("video-comment-downvotes").CountDocuments(tx, active)
	if err != nil {
		return nil, err
	}
	return bson.M{"upvoteCount": up, "downvoteCount": down}, nil
}
