package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

// Schema declares collections and indexes exclusively owned by domains.decorations.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "decorations",
		Order:    20,
		Suborder: 16,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "decoration-catalog",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "decoration_catalog_item_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("itemId")},
						Unique: true,
					},
					{
						Name: "decoration_catalog_slot_active",
						Keys: []datastore.IndexKey{
							datastore.AscKey("slot"),
							datastore.AscKey("active"),
						},
					},
				},
			},
			{
				Name:       "user-decorations",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "user_decorations_account_item",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("itemId"),
						},
						Unique: true,
					},
					{
						Name: "user_decorations_account_slot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("slot"),
						},
					},
				},
			},
			{
				Name:       "user-equipped-decorations",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "user_equipped_decorations_account_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
		},
	}
}
