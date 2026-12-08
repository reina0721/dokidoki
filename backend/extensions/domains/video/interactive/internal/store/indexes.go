package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	GraphsCollection      = "interactive-video-graphs"
	EndingStatsCollection = "interactive-ending-stats"
	UserEndingsCollection = "interactive-user-endings"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "interactive-video",
		Order:    52,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       GraphsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "videoUuid_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("videoUuid")},
						Unique: true,
					},
				},
			},
			{
				Name:       EndingStatsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "videoUuid_endingCode_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("endingCode"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:       UserEndingsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "videoUuid_accountId_endingCode_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("accountId"),
							datastore.AscKey("endingCode"),
						},
						Unique: true,
					},
					{
						Name: "videoUuid_accountId",
						Keys: []datastore.IndexKey{
							datastore.AscKey("videoUuid"),
							datastore.AscKey("accountId"),
						},
					},
				},
			},
		},
	}
}
