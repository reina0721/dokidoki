package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "feedgroups",
		Order:    130,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "feed-groups",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "feedGroupUuid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("feedGroupUuid")},
						Unique: true,
					},
					{
						Name: "feedGroupCreatorUuid_1_createDateTime_1_feedGroupUuid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("feedGroupCreatorUuid"),
							datastore.AscKey("createDateTime"),
							datastore.AscKey("feedGroupUuid"),
						},
					},
					{
						Name: "feedGroupCreatorUuid_1_uuidList_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("feedGroupCreatorUuid"),
							datastore.MultikeyKey("uuidList"),
						},
					},
					{
						Name: "isUpdatedAfterReview_1_createDateTime_1_feedGroupUuid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("isUpdatedAfterReview"),
							datastore.AscKey("createDateTime"),
							datastore.AscKey("feedGroupUuid"),
						},
					},
				},
			},
		},
	}
}
