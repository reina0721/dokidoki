// Package store implements MongoDB persistence, index preparation, and L1/L2
// translation caching for domains.translation.
package store

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	cacheCollection      = "translation-cache"
	dailyUsageCollection = "translation-daily-usage"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.translation.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "translation",
		Order:    62,
		Suborder: 1,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			if db == nil {
				return errors.New("translation database unavailable")
			}
			return EnsureIndexes(ctx, db)
		},
	}
}

// EnsureIndexes installs unique and TTL indexes on translation-cache and translation-daily-usage.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	cacheCol := db.Collection(cacheCollection)
	if _, err := cacheCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "textHash", Value: 1},
				{Key: "sourceLang", Value: 1},
				{Key: "targetLang", Value: 1},
			},
			Options: options.Index().SetName("translation_cache_unique_key").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "expiresAt", Value: 1}},
			Options: options.Index().SetName("translation_cache_expires_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}

	usageCol := db.Collection(dailyUsageCollection)
	if _, err := usageCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "actorKey", Value: 1},
				{Key: "dayKey", Value: 1},
			},
			Options: options.Index().SetName("translation_daily_usage_unique_actor_day").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "expiresAt", Value: 1}},
			Options: options.Index().SetName("translation_daily_usage_expires_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}

	return nil
}
