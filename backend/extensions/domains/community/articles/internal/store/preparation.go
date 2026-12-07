// Package store implements MongoDB persistence, index preparation, and asset-use scanning for domains.articles.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	articlesCollection               = "articles"
	removedArticlesCollection        = "removed-articles"
	anthologiesCollection            = "article-anthologies"
	anthologySubscriptionsCollection = "article-anthology-subscriptions"
	revisionsCollection              = "article-revisions"
	errataCollection                 = "article-errata"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.articles.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "articles",
		Order:    25,
		Suborder: 3,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all unique and query-serving indexes for the six articles collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	articlesCol := db.Collection(articlesCollection)
	if err := adapters.EnsureUniqueFields(ctx, articlesCol, "articleId"); err != nil {
		return err
	}
	if _, err := articlesCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "visibility", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "articleId", Value: -1},
			},
			Options: options.Index().SetName("articles_status_visibility_created_id"),
		},
		{
			Keys: bson.D{
				{Key: "authorAccountId", Value: 1},
				{Key: "status", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("articles_author_status_created"),
		},
	}); err != nil {
		return err
	}

	removedCol := db.Collection(removedArticlesCollection)
	if err := adapters.EnsureUniqueFields(ctx, removedCol, "articleId"); err != nil {
		return err
	}

	anthCol := db.Collection(anthologiesCollection)
	if err := adapters.EnsureUniqueFields(ctx, anthCol, "anthologyId"); err != nil {
		return err
	}
	if _, err := anthCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "ownerAccountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("anthologies_owner_created"),
		},
		{
			Keys: bson.D{
				{Key: "createdAt", Value: -1},
				{Key: "anthologyId", Value: -1},
			},
			Options: options.Index().SetName("anthologies_created_id"),
		},
	}); err != nil {
		return err
	}

	subCol := db.Collection(anthologySubscriptionsCollection)
	if _, err := subCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "anthologyId", Value: 1},
				{Key: "accountId", Value: 1},
			},
			Options: options.Index().SetName("anthology_subs_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "subscribedAt", Value: -1},
			},
			Options: options.Index().SetName("anthology_subs_account_time"),
		},
	}); err != nil {
		return err
	}

	revCol := db.Collection(revisionsCollection)
	if _, err := revCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "articleId", Value: 1},
			{Key: "revisionNumber", Value: -1},
		},
		Options: options.Index().SetName("revisions_article_number_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	errataCol := db.Collection(errataCollection)
	if err := adapters.EnsureUniqueFields(ctx, errataCol, "errataId"); err != nil {
		return err
	}
	if _, err := errataCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "articleId", Value: 1},
			{Key: "status", Value: 1},
			{Key: "createdAt", Value: -1},
		},
		Options: options.Index().SetName("errata_article_status_created"),
	}); err != nil {
		return err
	}

	return nil
}
