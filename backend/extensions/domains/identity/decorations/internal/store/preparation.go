package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.decorations.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "decorations",
		Order:    20,
		Suborder: 16,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			indexes := docconn.Adapters{}

			catalogCol := db.Collection("decoration-catalog")
			if err := indexes.EnsureUniqueFields(ctx, catalogCol, "itemId"); err != nil {
				return err
			}
			if _, err := catalogCol.Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys:    bson.D{{Key: "slot", Value: 1}, {Key: "active", Value: 1}},
				Options: options.Index().SetName("decoration_catalog_slot_active"),
			}); err != nil {
				return err
			}

			userCol := db.Collection("user-decorations")
			if _, err := userCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
				{
					Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "itemId", Value: 1}},
					Options: options.Index().SetName("user_decorations_account_item").SetUnique(true),
				},
				{
					Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "slot", Value: 1}},
					Options: options.Index().SetName("user_decorations_account_slot"),
				},
			}); err != nil {
				return err
			}

			equippedCol := db.Collection("user-equipped-decorations")
			return indexes.EnsureUniqueFields(ctx, equippedCol, "accountId")
		},
	}
}
