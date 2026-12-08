package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const visitorTTL = 90 * 24 * time.Hour

func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "profiles",
		Order:    20,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name:       "user-infos",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "UUID_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("UUID")},
						Unique: true,
					},
					{
						Name:   "uid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("uid")},
						Unique: true,
					},
					{
						Name:   "username_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("username")},
						Unique: true,
					},
					{
						Name:          "usernameLowerCase_unique_partial",
						Keys:          []datastore.IndexKey{datastore.AscKey("usernameLowerCase")},
						Unique:        true,
						PartialFilter: datastore.Gt("usernameLowerCase", ""),
					},
					{
						Name: "isUpdatedAfterReview_1_uid_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("isUpdatedAfterReview"),
							datastore.AscKey("uid"),
						},
					},
					{
						Name: "editDateTime_-1_UUID_-1",
						Keys: []datastore.IndexKey{
							datastore.DescKey("editDateTime"),
							datastore.DescKey("UUID"),
						},
					},
					{
						Name:          "mood_expiresAt_partial",
						Keys:          []datastore.IndexKey{datastore.AscKey("mood.expiresAt")},
						PartialFilter: datastore.Gt("mood.expiresAt", int64(0)),
					},
				},
			},
			{
				Name:       "user-settings",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "UUID_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("UUID")},
						Unique: true,
					},
					{
						Name:   "uid_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("uid")},
						Unique: true,
					},
				},
			},
			{
				Name:       "space-visitors",
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "spaceAccountId_1_visitorAccountId_1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("spaceAccountId"),
							datastore.AscKey("visitorAccountId"),
						},
						Unique: true,
					},
					{
						Name: "spaceAccountId_1_visitedAt_-1",
						Keys: []datastore.IndexKey{
							datastore.AscKey("spaceAccountId"),
							datastore.DescKey("visitedAt"),
						},
					},
					{
						Name:        "visitedAtDate_1",
						Keys:        []datastore.IndexKey{datastore.AscKey("visitedAtDate")},
						ExpireAfter: visitorTTL,
					},
				},
			},
		},
	}
}
