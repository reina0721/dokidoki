// Package store implements MongoDB persistence and index preparation for
// private feed-inbox and feed-watermarks collections owned by domains.feed.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	inboxCollection     = "feed-inbox"
	watermarkCollection = "feed-watermarks"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.feed.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "feed",
		Order:    55,
		Suborder: 1,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all timeline, deduplication, TTL, and watermark indexes for domains.feed.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	inboxCol := db.Collection(inboxCollection)
	if _, err := inboxCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "itemId", Value: -1},
			},
			Options: options.Index().SetName("feed_inbox_recipient_created_item"),
		},
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "kind", Value: 1},
				{Key: "itemId", Value: 1},
			},
			Options: options.Index().SetName("feed_inbox_recipient_kind_item_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "kind", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "itemId", Value: -1},
			},
			Options: options.Index().SetName("feed_inbox_recipient_kind_created_item"),
		},
		{
			Keys:    bson.D{{Key: "expiresAt", Value: 1}},
			Options: options.Index().SetName("feed_inbox_expires_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}

	wmCol := db.Collection(watermarkCollection)
	if _, err := wmCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "accountId", Value: 1},
			{Key: "kind", Value: 1},
		},
		Options: options.Index().SetName("feed_watermarks_account_kind_unique").SetUnique(true),
	}); err != nil {
		return err
	}
	return nil
}
