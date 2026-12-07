package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const collectionName = "user-data-exports"

func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "dataexport",
		Order:    20,
		Suborder: 9,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			col := db.Collection(collectionName)
			adapters := docconn.Adapters{}
			if err := adapters.EnsureUniqueFields(ctx, col, "exportId"); err != nil {
				return err
			}
			if _, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys:    bson.D{{Key: "accountId", Value: 1}, {Key: "requestedAt", Value: -1}},
				Options: options.Index().SetName("dataexports_account_requested"),
			}); err != nil {
				return err
			}
			_, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
				Keys:    bson.D{{Key: "status", Value: 1}, {Key: "expiresAt", Value: 1}},
				Options: options.Index().SetName("dataexports_status_expires"),
			})
			return err
		},
	}
}
