package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colReactions      = "content-reactions"
	colReactionCounts = "content-reaction-counts"
	colCoinWallets    = "user-coin-wallets"
	colCoinGifts      = "content-coin-gifts"
	colCoinLedger     = "content-coin-ledger"
)

// Schema returns the datastore.schemas@1 schema specification for all five reactions collections.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "reactions",
		Order:    57,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name: colReactions,
				Indexes: []datastore.IndexSpec{
					{
						Name: "target_account_reaction_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("accountId"),
							datastore.AscKey("reactionKey"),
						},
						Unique: true,
					},
					{
						Name: "account_reaction_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("reactionKey"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "account_reaction_targetType_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("reactionKey"),
							datastore.AscKey("targetType"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "account_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colReactionCounts,
				Indexes: []datastore.IndexSpec{
					{
						Name: "targetType_targetId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
						},
						Unique: true,
					},
				},
			},
			{
				Name: colCoinWallets,
				Indexes: []datastore.IndexSpec{
					{
						Name: "uid_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("uid"),
						},
					},
				},
			},
			{
				Name: colCoinGifts,
				Indexes: []datastore.IndexSpec{
					{
						Name: "target_account_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("targetType"),
							datastore.AscKey("targetId"),
							datastore.AscKey("accountId"),
						},
						Unique: true,
					},
					{
						Name: "account_lastCoinedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("lastCoinedAt"),
						},
					},
					{
						Name: "account_targetType_lastCoinedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("targetType"),
							datastore.DescKey("lastCoinedAt"),
						},
					},
				},
			},
			{
				Name: colCoinLedger,
				Indexes: []datastore.IndexSpec{
					{
						Name: "entryId_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("entryId"),
						},
						Unique: true,
					},
					{
						Name: "account_createdAt_entryId_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("entryId"),
						},
					},
				},
			},
		},
	}
}
