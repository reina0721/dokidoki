package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colVault     = "vanity-vault"
	colSkipRules = "vanity-skip-rules"
	colVouchers  = "vanity-vouchers"
	colHandles   = "vanity-handles"
)

// EnsureIndexes installs unique and read-path indexes across all four vanity collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colVault,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "entryId", Value: 1}}, Options: options.Index().SetName("entryId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "kind", Value: 1}, {Key: "number", Value: 1}}, Options: options.Index().SetName("kind_number_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "kind", Value: 1}, {Key: "status", Value: 1}, {Key: "tier", Value: 1}, {Key: "number", Value: 1}}, Options: options.Index().SetName("kind_status_tier_number")},
				{Keys: bson.D{{Key: "assignedAccountId", Value: 1}}, Options: options.Index().SetName("assigned_account")},
			},
		},
		{
			col: colSkipRules,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "ruleId", Value: 1}}, Options: options.Index().SetName("ruleId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "kind", Value: 1}, {Key: "enabled", Value: 1}}, Options: options.Index().SetName("kind_enabled")},
			},
		},
		{
			col: colVouchers,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "voucherId", Value: 1}}, Options: options.Index().SetName("voucherId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "voucherCode", Value: 1}}, Options: options.Index().SetName("voucherCode_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "ownerAccountId", Value: 1}, {Key: "status", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("owner_status_created")},
				{Keys: bson.D{{Key: "redeemedByAccountId", Value: 1}}, Options: options.Index().SetName("redeemed_by_account")},
			},
		},
		{
			col: colHandles,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "normalizedHandle", Value: 1}}, Options: options.Index().SetName("normalizedHandle_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}}, Options: options.Index().SetName("accountId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "uid", Value: 1}}, Options: options.Index().SetName("uid_lookup")},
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
