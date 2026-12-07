package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colMoments        = "community-moments"
	colRemovedMoments = "removed-moments"
	colMomentVotes    = "moment-votes"
)

// Preparation returns the database.setup@1 preparation registering all moments indexes.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "moments",
		Order:    55,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			if db == nil {
				return nil
			}
			return EnsureIndexes(ctx, db)
		},
	}
}

// EnsureIndexes creates all required unique and compound indexes across
// community-moments, removed-moments, and moment-votes.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	momentsCol := db.Collection(colMoments)
	_, err := momentsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "momentId", Value: 1}},
			Options: options.Index().SetName("momentId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "visibility", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "momentId", Value: -1},
			},
			Options: options.Index().SetName("status_visibility_createdAt_momentId_desc"),
		},
		{
			Keys: bson.D{
				{Key: "authorAccountId", Value: 1},
				{Key: "status", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "momentId", Value: -1},
			},
			Options: options.Index().SetName("author_status_createdAt_momentId_desc"),
		},
		{
			Keys: bson.D{
				{Key: "topics", Value: 1},
				{Key: "status", Value: 1},
				{Key: "visibility", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("topics_status_visibility_createdAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "repost.rootMomentId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("repost_rootMomentId_createdAt_desc"),
		},
	})
	if err != nil {
		return err
	}

	removedCol := db.Collection(colRemovedMoments)
	_, err = removedCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "momentId", Value: 1}},
		Options: options.Index().SetName("momentId_unique").SetUnique(true),
	})
	if err != nil {
		return err
	}

	votesCol := db.Collection(colMomentVotes)
	_, err = votesCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "momentId", Value: 1}, {Key: "accountId", Value: 1}},
			Options: options.Index().SetName("momentId_accountId_unique").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("accountId_createdAt_desc"),
		},
	})
	return err
}
