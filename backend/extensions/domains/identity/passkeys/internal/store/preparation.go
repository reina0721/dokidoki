package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	ColCredentials = "webauthn-credentials"
	ColChallenges  = "webauthn-challenges"
)

// Schema returns the datastore.schemas@1 specification for domains.passkeys.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "passkeys",
		Order:    20,
		Suborder: 19,
		Collections: []datastore.CollectionSpec{
			{
				Name:       ColCredentials,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "credentialId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("credentialId")},
						Unique: true,
					},
					{
						Name: "account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:        ColChallenges,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAt",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "challengeId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("challengeId")},
						Unique: true,
					},
					{
						Name: "account_kind",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("kind"),
						},
					},
				},
			},
		},
	}
}
