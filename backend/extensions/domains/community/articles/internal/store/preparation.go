// Package store implements datastore persistence, 9-collection schema declaration,
// sequence reservation, index inspection, and asset-use scanning for domains.articles.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	articleNoSequenceKey = "article:no"

	articlesCollection               = "articles"
	workingDraftsCollection          = "article-working-drafts"
	revisionsCollection              = "article-revisions"
	errataCollection                 = "article-errata"
	collaboratorsCollection          = "article-collaborators"
	attachmentsCollection            = "article-attachments"
	anthologiesCollection            = "article-anthologies"
	anthologySubscriptionsCollection = "article-anthology-subscriptions"
	removedArticlesCollection        = "removed-articles"
)

// Schema declares the 9 collections, composite indexes, and sequence prefixes exclusively owned by domains.articles.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:               "articles",
		Order:            25,
		Suborder:         3,
		SequencePrefixes: []string{"article:"},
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
						Name:          "articleNo_1",
						Keys:          []datastore.IndexKey{datastore.AscKey("articleNo")},
						Unique:        true,
						PartialFilter: datastore.Gt("articleNo", int64(0)),
					},
					{
						Name: "articles_status_visibility_circleOnly_published_id",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.AscKey("circleOnly"),
							datastore.DescKey("publishedAt"),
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
						Name: "articles_circle_status_pinned_replied",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.DescKey("circlePinned"),
							datastore.DescKey("lastRepliedAt"),
						},
					},
					{
						Name: "articles_circle_status_pinned_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.DescKey("circlePinned"),
							datastore.DescKey("hotScore"),
						},
					},
					{
						Name: "articles_circle_status_pinned_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.DescKey("circlePinned"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "articles_circle_status_flair_pinned_replied",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.AscKey("flairId"),
							datastore.DescKey("circlePinned"),
							datastore.DescKey("lastRepliedAt"),
						},
					},
					{
						Name: "articles_circle_status_essence_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("circleId"),
							datastore.AscKey("status"),
							datastore.AscKey("circleEssence"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "articles_partition_status_visibility_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("partition"),
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("hotScore"),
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
					{
						Name: "articles_status_collaborators_publishedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("collaboratorAccountIds"),
							datastore.DescKey("publishedAt"),
						},
					},
				},
			},
			{
				Name:       workingDraftsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "articleId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("articleId")},
						Unique: true,
					},
					{
						Name: "working_drafts_author_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.DescKey("updatedAt"),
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
			{
				Name:       collaboratorsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "collaborators_article_account_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("articleId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "collaborators_account_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "collaborators_article_status_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("articleId"),
							datastore.AscKey("status"),
							datastore.AscKey("sortOrder"),
						},
					},
				},
			},
			{
				Name:       attachmentsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "attachmentId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("attachmentId")},
						Unique: true,
					},
					{
						Name: "attachments_article_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("articleId"),
							datastore.AscKey("sortOrder"),
						},
					},
					{
						Name: "attachments_assetKey",
						Keys: []datastore.IndexKey{
							datastore.AscKey("assetKey"),
						},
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
				Name:       removedArticlesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "articleId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("articleId")},
						Unique: true,
					},
					{
						Name: "removed_articles_deleted_desc",
						Keys: []datastore.IndexKey{
							datastore.DescKey("deletedAt"),
						},
					},
				},
			},
		},
	}
}
