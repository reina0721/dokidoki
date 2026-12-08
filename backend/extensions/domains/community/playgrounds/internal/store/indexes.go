package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colAchievementDefs    = "achievement-definitions"
	colAchievementUnlocks = "achievement-unlocks"
	colFloorRaffles       = "floor-raffles"
	colFloorRaffleResults = "floor-raffle-results"
	colFestivalThemes     = "festival-themes"
	colPassphraseAirdrops = "passphrase-airdrops"
	colAirdropClaims      = "passphrase-airdrop-claims"
	colTimeCapsules       = "time-capsules"
)

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       colAchievementDefs,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "achievementId_unique", Keys: []datastore.IndexKey{datastore.AscKey("achievementId")}, Unique: true},
				{Name: "enabled_sort_created", Keys: []datastore.IndexKey{datastore.AscKey("enabled"), datastore.AscKey("sortOrder"), datastore.AscKey("createdAt")}},
			},
		},
		{
			Name:       colAchievementUnlocks,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "achievement_account_unique", Keys: []datastore.IndexKey{datastore.AscKey("achievementId"), datastore.AscKey("accountId")}, Unique: true},
				{
					Name:          "achievement_cert_unique",
					Keys:          []datastore.IndexKey{datastore.AscKey("achievementId"), datastore.AscKey("certNumber")},
					Unique:        true,
					PartialFilter: datastore.Gt("certNumber", int64(0)),
				},
				{Name: "account_unlocked", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("unlockedAt")}},
				{Name: "uid_unlocked", Keys: []datastore.IndexKey{datastore.AscKey("uid"), datastore.DescKey("unlockedAt")}},
			},
		},
		{
			Name:       colFloorRaffles,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "raffleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("raffleId")}, Unique: true},
				{Name: "target_created", Keys: []datastore.IndexKey{datastore.AscKey("targetType"), datastore.AscKey("targetRef"), datastore.DescKey("createdAt")}},
				{Name: "creator_created", Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colFloorRaffleResults,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "raffleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("raffleId")}, Unique: true},
			},
		},
		{
			Name:       colFestivalThemes,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "themeId_unique", Keys: []datastore.IndexKey{datastore.AscKey("themeId")}, Unique: true},
				{Name: "active_window", Keys: []datastore.IndexKey{datastore.AscKey("enabled"), datastore.AscKey("killSwitch"), datastore.AscKey("startAt"), datastore.AscKey("endAt")}},
			},
		},
		{
			Name:       colPassphraseAirdrops,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "airdropId_unique", Keys: []datastore.IndexKey{datastore.AscKey("airdropId")}, Unique: true},
				{Name: "passphraseHash_unique", Keys: []datastore.IndexKey{datastore.AscKey("passphraseHash")}, Unique: true},
				{Name: "airdrop_window", Keys: []datastore.IndexKey{datastore.AscKey("enabled"), datastore.AscKey("startAt"), datastore.AscKey("endAt")}},
			},
		},
		{
			Name:       colAirdropClaims,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "airdrop_account_unique", Keys: []datastore.IndexKey{datastore.AscKey("airdropId"), datastore.AscKey("accountId")}, Unique: true},
				{Name: "account_claimed", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("claimedAt")}},
			},
		},
		{
			Name:       colTimeCapsules,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "capsuleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("capsuleId")}, Unique: true},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
				{Name: "visibility_unlockAt", Keys: []datastore.IndexKey{datastore.AscKey("visibility"), datastore.AscKey("unlockAt")}},
			},
		},
	}
}
