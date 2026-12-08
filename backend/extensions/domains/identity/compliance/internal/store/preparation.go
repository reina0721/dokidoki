package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	realnameCollection  = "user-realname-verifications"
	youthModeCollection = "user-youth-modes"
)

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "compliance",
		Order:    20,
		Suborder: 8,
		Collections: []datastore.CollectionSpec{
			{
				Name:       realnameCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "user_realname_verifications_account_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
					{
						Name:   "user_realname_verifications_document_hash_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("documentHash")},
						Unique: true,
					},
				},
			},
			{
				Name:       youthModeCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "user_youth_modes_account_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
		},
	}
}
