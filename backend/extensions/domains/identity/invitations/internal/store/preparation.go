package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "invitations", Order: 20, Suborder: 2, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		db := docconn.Database(connection)
		col := db.Collection("user-invitation-codes")
		indexes := docconn.Adapters{}
		if err := indexes.EnsureUniqueFields(ctx, col, "invitationCode"); err != nil {
			return err
		}
		_, err := col.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "creatorUid", Value: 1}, {Key: "generationDateTime", Value: -1}},
			Options: options.Index().SetName("invitations_creator_generated"),
		})
		return err
	}}
}
