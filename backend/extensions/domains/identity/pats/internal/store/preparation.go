package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const colPersonalAccessTokens = "personal-access-tokens"

// Schema returns the datastore.schemas@1 specification for domains.pats.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "pats",
		Order:    20,
		Suborder: 18,
		Collections: []datastore.CollectionSpec{
			{
				Name:       colPersonalAccessTokens,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "tokenId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("tokenId")},
						Unique: true,
					},
					{
						Name:   "tokenHash_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("tokenHash")},
						Unique: true,
					},
					{
						Name: "account_revoked_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("revokedAt"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "expiresAt_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("expiresAt")},
					},
				},
			},
		},
	}
}
