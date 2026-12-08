package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	CollectionsCollection   = "video-collections"
	SubscriptionsCollection = "video-collection-subscriptions"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "video-collections",
		Order:    53,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       CollectionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "collectionId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("collectionId")},
						Unique: true,
					},
					{
						Name: "ownerAccountId_updatedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerAccountId"),
							datastore.AscKey("updatedAt"),
						},
					},
					{
						Name: "ownerUid_visibility_updatedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerUid"),
							datastore.AscKey("visibility"),
							datastore.AscKey("updatedAt"),
						},
					},
				},
			},
			{
				Name:       SubscriptionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "collectionId_accountId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("collectionId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "accountId_subscribedAt",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("subscribedAt"),
						},
					},
				},
			},
		},
	}
}
