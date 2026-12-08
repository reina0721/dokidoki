package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const collectionName = "user-data-exports"

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "dataexport",
		Order:    20,
		Suborder: 9,
		Collections: []datastore.CollectionSpec{
			{
				Name:       collectionName,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "dataexports_export_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("exportId")},
						Unique: true,
					},
					{
						Name: "dataexports_account_requested",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("requestedAt"),
						},
					},
					{
						Name: "dataexports_status_expires",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("expiresAt"),
						},
					},
				},
			},
		},
	}
}
