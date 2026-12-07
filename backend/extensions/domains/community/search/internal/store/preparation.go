// Package store implements MongoDB persistence and index preparation for the five
// private collections owned by domains.search.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	documentsCollection   = "search-documents"
	synonymsCollection    = "search-synonyms"
	userHistoryCollection = "search-user-history"
	hotEventsCollection   = "search-hot-events"
	hotBoardCollection    = "search-hot-board"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.search.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "search",
		Order:    26,
		Suborder: 5,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs unique, query-serving, and TTL indexes across all five search collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	docCol := db.Collection(documentsCollection)
	if err := adapters.EnsureUniqueFields(ctx, docCol, "docKey"); err != nil {
		return err
	}
	if _, err := docCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "id", Value: 1},
			},
			Options: options.Index().SetName("search_documents_kind_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("search_documents_kind_published"),
		},
		{
			Keys: bson.D{
				{Key: "partition", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("search_documents_partition_published"),
		},
		{
			Keys: bson.D{
				{Key: "authorUid", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("search_documents_author_published"),
		},
		{
			Keys: bson.D{
				{Key: "hasEmbedding", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("search_documents_has_embedding"),
		},
		{
			Keys: bson.D{
				{Key: "hasImage", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("search_documents_has_image"),
		},
	}); err != nil {
		return err
	}

	synCol := db.Collection(synonymsCollection)
	if err := adapters.EnsureUniqueFields(ctx, synCol, "groupId"); err != nil {
		return err
	}
	if _, err := synCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "enabled", Value: 1},
			{Key: "updatedAt", Value: -1},
		},
		Options: options.Index().SetName("search_synonyms_enabled_updated"),
	}); err != nil {
		return err
	}

	histCol := db.Collection(userHistoryCollection)
	if err := adapters.EnsureUniqueFields(ctx, histCol, "termId"); err != nil {
		return err
	}
	if _, err := histCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "normalizedQuery", Value: 1},
			},
			Options: options.Index().SetName("search_user_history_account_norm_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("search_user_history_account_updated"),
		},
	}); err != nil {
		return err
	}

	eventsCol := db.Collection(hotEventsCollection)
	if _, err := eventsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "bucketHour", Value: 1},
				{Key: "normalizedQuery", Value: 1},
				{Key: "actorKey", Value: 1},
			},
			Options: options.Index().SetName("search_hot_events_bucket_query_actor_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "bucketHour", Value: -1},
			},
			Options: options.Index().SetName("search_hot_events_bucket_desc"),
		},
		{
			Keys:    bson.D{{Key: "expiresAtDate", Value: 1}},
			Options: options.Index().SetName("search_hot_events_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}

	boardCol := db.Collection(hotBoardCollection)
	if err := adapters.EnsureUniqueFields(ctx, boardCol, "normalizedQuery"); err != nil {
		return err
	}
	if _, err := boardCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "blocked", Value: 1},
			{Key: "pinned", Value: -1},
			{Key: "pinOrder", Value: 1},
			{Key: "score", Value: -1},
		},
		Options: options.Index().SetName("search_hot_board_rank"),
	}); err != nil {
		return err
	}

	return nil
}
