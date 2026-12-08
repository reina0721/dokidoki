package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colMoments        = "community-moments"
	colRemovedMoments = "removed-moments"
	colMomentVotes    = "moment-votes"
)

// Schema returns the datastore.schemas@1 specification declaring all moments collections and indexes.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "moments",
		Order:    55,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       colMoments,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "momentId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("momentId")},
						Unique: true,
					},
					{
						Name: "status_visibility_createdAt_momentId_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("momentId"),
						},
					},
					{
						Name: "author_status_createdAt_momentId_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("momentId"),
						},
					},
					{
						Name: "topics_status_visibility_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("topics"),
							datastore.AscKey("status"),
							datastore.AscKey("visibility"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "status_tagIds_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.MultikeyKey("tagIds"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "repost_rootMomentId_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("repost.rootMomentId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       colRemovedMoments,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "momentId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("momentId")},
						Unique: true,
					},
				},
			},
			{
				Name:       colMomentVotes,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "momentId_accountId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("momentId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "accountId_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
