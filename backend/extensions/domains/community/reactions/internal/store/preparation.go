package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colReactions      = "content-reactions"
	colReactionCounts = "content-reaction-counts"
	colCoinWallets    = "user-coin-wallets"
	colCoinGifts      = "content-coin-gifts"
	colCoinLedger     = "content-coin-ledger"
)

// Preparation returns the database.setup@1 preparation registering all reactions and coin indexes.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "reactions",
		Order:    57,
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

// EnsureIndexes creates all unique and query indexes across the five reactions collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection(colReactions).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "targetType", Value: 1},
				{Key: "targetId", Value: 1},
				{Key: "accountId", Value: 1},
				{Key: "reactionKey", Value: 1},
			},
			Options: options.Index().SetName("target_account_reaction_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "reactionKey", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("account_reaction_createdAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "reactionKey", Value: 1},
				{Key: "targetType", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("account_reaction_targetType_createdAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("account_createdAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colReactionCounts).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "targetType", Value: 1},
			{Key: "targetId", Value: 1},
		},
		Options: options.Index().SetName("targetType_targetId_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colCoinWallets).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "uid", Value: 1}},
		Options: options.Index().SetName("uid_idx"),
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colCoinGifts).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "targetType", Value: 1},
				{Key: "targetId", Value: 1},
				{Key: "accountId", Value: 1},
			},
			Options: options.Index().SetName("target_account_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "lastCoinedAt", Value: -1},
			},
			Options: options.Index().SetName("account_lastCoinedAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "targetType", Value: 1},
				{Key: "lastCoinedAt", Value: -1},
			},
			Options: options.Index().SetName("account_targetType_lastCoinedAt_desc"),
		},
	}); err != nil {
		return err
	}

	_, err := db.Collection(colCoinLedger).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "entryId", Value: 1}},
			Options: options.Index().SetName("entryId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "entryId", Value: -1},
			},
			Options: options.Index().SetName("account_createdAt_entryId_desc"),
		},
	})
	return err
}
