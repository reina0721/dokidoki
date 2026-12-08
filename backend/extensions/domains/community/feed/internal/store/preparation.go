// Package store implements engine-agnostic datastore persistence and schema declaration
// for private feed-inbox and feed-watermarks collections owned by domains.feed.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	inboxCollection     = "feed-inbox"
	watermarkCollection = "feed-watermarks"
)

// Schema declares collections, indexes, and TTL retention exclusively owned by domains.feed.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "feed",
		Order:    55,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name:        inboxCollection,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAt",
				Indexes: []datastore.IndexSpec{
					{
						Name: "feed_inbox_recipient_created_item",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("itemId"),
						},
					},
					{
						Name: "feed_inbox_recipient_kind_item_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.AscKey("kind"),
							datastore.AscKey("itemId"),
						},
						Unique: true,
					},
					{
						Name: "feed_inbox_recipient_kind_created_item",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.AscKey("kind"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("itemId"),
						},
					},
				},
			},
			{
				Name:       watermarkCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "feed_watermarks_account_kind_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("kind"),
						},
						Unique: true,
					},
				},
			},
		},
	}
}
