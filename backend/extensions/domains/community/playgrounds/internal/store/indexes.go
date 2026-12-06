package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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
	colSequenceValues     = "sequence-values"
)

// EnsureIndexes installs unique and read-path indexes across all eight playgrounds collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colAchievementDefs,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "achievementId", Value: 1}}, Options: options.Index().SetName("achievementId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "enabled", Value: 1}, {Key: "sortOrder", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("enabled_sort_created")},
			},
		},
		{
			col: colAchievementUnlocks,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "achievementId", Value: 1}, {Key: "accountId", Value: 1}}, Options: options.Index().SetName("achievement_account_unique").SetUnique(true)},
				{
					Keys: bson.D{{Key: "achievementId", Value: 1}, {Key: "certNumber", Value: 1}},
					Options: options.Index().
						SetName("achievement_cert_unique").
						SetUnique(true).
						SetPartialFilterExpression(bson.M{"certNumber": bson.M{"$gt": int64(0)}}),
				},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "unlockedAt", Value: -1}}, Options: options.Index().SetName("account_unlocked")},
				{Keys: bson.D{{Key: "uid", Value: 1}, {Key: "unlockedAt", Value: -1}}, Options: options.Index().SetName("uid_unlocked")},
			},
		},
		{
			col: colFloorRaffles,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "raffleId", Value: 1}}, Options: options.Index().SetName("raffleId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "targetType", Value: 1}, {Key: "targetRef", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("target_created")},
				{Keys: bson.D{{Key: "creatorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("creator_created")},
			},
		},
		{
			col: colFloorRaffleResults,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "raffleId", Value: 1}}, Options: options.Index().SetName("raffleId_unique").SetUnique(true)},
			},
		},
		{
			col: colFestivalThemes,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "themeId", Value: 1}}, Options: options.Index().SetName("themeId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "enabled", Value: 1}, {Key: "killSwitch", Value: 1}, {Key: "startAt", Value: 1}, {Key: "endAt", Value: 1}}, Options: options.Index().SetName("active_window")},
			},
		},
		{
			col: colPassphraseAirdrops,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "airdropId", Value: 1}}, Options: options.Index().SetName("airdropId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "passphraseHash", Value: 1}}, Options: options.Index().SetName("passphraseHash_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "enabled", Value: 1}, {Key: "startAt", Value: 1}, {Key: "endAt", Value: 1}}, Options: options.Index().SetName("airdrop_window")},
			},
		},
		{
			col: colAirdropClaims,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "airdropId", Value: 1}, {Key: "accountId", Value: 1}}, Options: options.Index().SetName("airdrop_account_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "claimedAt", Value: -1}}, Options: options.Index().SetName("account_claimed")},
			},
		},
		{
			col: colTimeCapsules,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "capsuleId", Value: 1}}, Options: options.Index().SetName("capsuleId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("account_created")},
				{Keys: bson.D{{Key: "visibility", Value: 1}, {Key: "unlockAt", Value: 1}}, Options: options.Index().SetName("visibility_unlockAt")},
			},
		},
	}
	for _, sp := range specs {
		if _, err := db.Collection(sp.col).Indexes().CreateMany(ctx, sp.models); err != nil {
			return err
		}
	}
	return nil
}
