package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "invitations",
		Order:    20,
		Suborder: 2,
		Collections: []datastore.CollectionSpec{
			{
				Name:       invitations,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "invitationCode_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("invitationCode")},
						Unique: true,
					},
					{
						Name: "invitations_creator_generated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorUid"),
							datastore.DescKey("generationDateTime"),
						},
					},
				},
			},
			{
				Name:       issuerLocks,
				PrimaryKey: "_id",
			},
		},
	}
}
