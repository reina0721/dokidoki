package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/badges/api"
)

// Schema declares collections and indexes exclusively owned by domains.badges.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "badges",
		Order:    20,
		Suborder: 15,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "official-verifications",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "official_verifications_account_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
			{
				Name:       "official-verification-applications",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "official_verification_apps_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("applicationId")},
						Unique: true,
					},
					{
						Name: "official_verification_apps_account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "official_verification_apps_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("createdAt"),
						},
					},
					{
						Name:          "official_verification_apps_pending_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique:        true,
						PartialFilter: datastore.Eq("status", api.StatusPending),
					},
				},
			},
		},
	}
}
