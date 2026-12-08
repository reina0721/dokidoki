package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	VotesCollection    = "video-votes"
	CountersCollection = "video-vote-counters"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "video-vote",
		Order:    70,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       VotesCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "videoUuid_accountId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "videoUuid_direction",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("direction"),
						},
					},
				},
			},
			{
				Name:       CountersCollection,
				PrimaryKey: "_id",
			},
		},
	}
}
