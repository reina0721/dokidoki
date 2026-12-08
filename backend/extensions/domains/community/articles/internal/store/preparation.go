// Package store implements datastore persistence, schema declaration, and asset-use scanning for domains.articles.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	articlesCollection               = "articles"
	removedArticlesCollection        = "removed-articles"
	anthologiesCollection            = "article-anthologies"
	anthologySubscriptionsCollection = "article-anthology-subscriptions"
	revisionsCollection              = "article-revisions"
	errataCollection                 = "article-errata"
)

// Schema declares collections and indexes exclusively owned by domains.articles.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "articles",
		Order:    25,
		Suborder: 3,
		Collections: []datastore.CollectionSpec{
			{
				Name:       articlesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "articleId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("articleId")},
						Unique: true,
					},
					{
						Name: "articles_status_visibility_created_id",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("articleId"),
						},
					},
					{
						Name: "articles_author_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "articles_status_tagIds_publishedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("tagIds"),
							datastore.DescKey("publishedAt"),
						},
					},
				},
			},
			{
				Name:       removedArticlesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "articleId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("articleId")},
						Unique: true,
					},
				},
			},
			{
				Name:       anthologiesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "anthologyId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("anthologyId")},
						Unique: true,
					},
					{
						Name: "anthologies_owner_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "anthologies_created_id",
						Keys: []datastore.IndexKey{
							datastore.DescKey("createdAt"),
							datastore.DescKey("anthologyId"),
						},
					},
				},
			},
			{
				Name:       anthologySubscriptionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "anthology_subs_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("anthologyId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "anthology_subs_account_time",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("subscribedAt"),
						},
					},
				},
			},
			{
				Name:       revisionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "revisions_article_number_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("articleId"),
							datastore.DescKey("revisionNumber"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:       errataCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "errataId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("errataId")},
						Unique: true,
					},
					{
						Name: "errata_article_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("articleId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
