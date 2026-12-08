// Package store implements engine-agnostic datastore persistence and schema
// declaration for the five private collections owned by domains.search.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	documentsCollection   = "search-documents"
	synonymsCollection    = "search-synonyms"
	userHistoryCollection = "search-user-history"
	hotEventsCollection   = "search-hot-events"
	hotBoardCollection    = "search-hot-board"
)

// Schema declares collections and indexes exclusively owned by domains.search.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "search",
		Order:    26,
		Suborder: 5,
		Collections: []datastore.CollectionSpec{
			{
				Name:       documentsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "docKey_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("docKey")},
						Unique: true,
					},
					{
						Name: "search_documents_kind_id_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.AscKey("id"),
						},
						Unique: true,
					},
					{
						Name: "search_documents_kind_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "search_documents_partition_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("partition"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "search_documents_author_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorUid"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "search_documents_has_embedding",
						Keys: []datastore.IndexKey{
							datastore.AscKey("hasEmbedding"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "search_documents_has_image",
						Keys: []datastore.IndexKey{
							datastore.AscKey("hasImage"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
			{
				Name:       synonymsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "groupId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("groupId")},
						Unique: true,
					},
					{
						Name: "search_synonyms_enabled_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("enabled"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
			{
				Name:       userHistoryCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "termId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("termId")},
						Unique: true,
					},
					{
						Name: "search_user_history_account_norm_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("normalizedQuery"),
						},
						Unique: true,
					},
					{
						Name: "search_user_history_account_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
			{
				Name:        hotEventsCollection,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAtDate",
				Indexes: []datastore.IndexSpec{
					{
						Name: "search_hot_events_bucket_query_actor_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("bucketHour"),
							datastore.AscKey("normalizedQuery"),
							datastore.AscKey("actorKey"),
						},
						Unique: true,
					},
					{
						Name: "search_hot_events_bucket_desc",
						Keys: []datastore.IndexKey{datastore.DescKey("bucketHour")},
					},
				},
			},
			{
				Name:       hotBoardCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "normalizedQuery_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("normalizedQuery")},
						Unique: true,
					},
					{
						Name: "search_hot_board_rank",
						Keys: []datastore.IndexKey{
							datastore.AscKey("blocked"),
							datastore.DescKey("pinned"),
							datastore.AscKey("pinOrder"),
							datastore.DescKey("score"),
						},
					},
				},
			},
		},
	}
}
