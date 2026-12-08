package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "relationships",
		Order:    120,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "followings",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "followerUuid_1_followingUuid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("followerUuid"),
							datastore.AscKey("followingUuid"),
						},
						Unique: true,
					},
					{
						Name: "followerUuid_1_followingCreateTime_1__id_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("followerUuid"),
							datastore.AscKey("followingCreateTime"),
							datastore.AscKey("_id"),
						},
					},
					{
						Name: "followingUuid_1_followingCreateTime_1__id_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("followingUuid"),
							datastore.AscKey("followingCreateTime"),
							datastore.AscKey("_id"),
						},
					},
					{
						Name: "followingUuid_1_relationType_1_followerUuid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("followingUuid"),
							datastore.AscKey("relationType"),
							datastore.AscKey("followerUuid"),
						},
					},
					{
						Name: "followerUuid_1_relationType_1_followingCreateTime_1__id_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("followerUuid"),
							datastore.AscKey("relationType"),
							datastore.AscKey("followingCreateTime"),
							datastore.AscKey("_id"),
						},
					},
				},
			},
			{
				Name:       "relationship-aliases",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "ownerAccountId_1_targetAccountId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerAccountId"),
							datastore.AscKey("targetAccountId"),
						},
						Unique: true,
					},
					{
						Name: "ownerAccountId_1_updatedAt_1__id_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ownerAccountId"),
							datastore.AscKey("updatedAt"),
							datastore.AscKey("_id"),
						},
					},
				},
			},
			{
				Name:       "relationship-counters",
				PrimaryKey: "_id",
			},
		},
	}
}
