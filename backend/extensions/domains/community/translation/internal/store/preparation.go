// Package store implements engine-agnostic datastore persistence, schema declaration,
// and L1/L2 translation caching for domains.translation.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	cacheCollection      = "translation-cache"
	dailyUsageCollection = "translation-daily-usage"
)

// Schema declares collections, indexes, and TTL retention exclusively owned by domains.translation.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "translation",
		Order:    62,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name:        cacheCollection,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAt",
				Indexes: []datastore.IndexSpec{
					{
						Name: "translation_cache_unique_key",
						Keys: []datastore.IndexKey{
							datastore.AscKey("textHash"),
							datastore.AscKey("sourceLang"),
							datastore.AscKey("targetLang"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:        dailyUsageCollection,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAt",
				Indexes: []datastore.IndexSpec{
					{
						Name: "translation_daily_usage_unique_actor_day",
						Keys: []datastore.IndexKey{
							datastore.AscKey("actorKey"),
							datastore.AscKey("dayKey"),
						},
						Unique: true,
					},
				},
			},
		},
	}
}
