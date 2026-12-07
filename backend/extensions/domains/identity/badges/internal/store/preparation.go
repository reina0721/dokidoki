package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.badges.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "badges",
		Order:    20,
		Suborder: 15,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			indexes := docconn.Adapters{}

			verifCol := db.Collection("official-verifications")
			if err := indexes.EnsureUniqueFields(ctx, verifCol, "accountId"); err != nil {
				return err
			}

			appCol := db.Collection("official-verification-applications")
			if err := indexes.EnsureUniqueFields(ctx, appCol, "applicationId"); err != nil {
				return err
			}
			_, err := appCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
				{
					Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}},
					Options: options.Index().
						SetName("official_verification_apps_account_created"),
				},
				{
					Keys: bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: 1}},
					Options: options.Index().
						SetName("official_verification_apps_status_created"),
				},
				{
					Keys: bson.D{{Key: "accountId", Value: 1}},
					Options: options.Index().
						SetName("official_verification_apps_pending_unique").
						SetUnique(true).
						SetPartialFilterExpression(bson.M{"status": "pending"}),
				},
			})
			return err
		},
	}
}
