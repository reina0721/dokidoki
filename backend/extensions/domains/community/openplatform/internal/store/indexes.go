package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colWebhooks          = "openplatform-webhooks"
	colWebhookDeliveries = "openplatform-webhook-deliveries"
	colBots              = "openplatform-bots"
	colBotCommands       = "openplatform-bot-commands"
	colSyndicationItems  = "openplatform-syndication-items"
)

// EnsureIndexes installs unique and read-path indexes across all five openplatform collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colWebhooks,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "webhookId", Value: 1}}, Options: options.Index().SetName("webhookId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "ownerType", Value: 1}, {Key: "ownerId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("owner_created")},
				{Keys: bson.D{{Key: "creatorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("creator_created")},
			},
		},
		{
			col: colWebhookDeliveries,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "deliveryId", Value: 1}}, Options: options.Index().SetName("deliveryId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "webhookId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("webhook_created")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "nextRetryAt", Value: 1}}, Options: options.Index().SetName("status_nextRetry")},
			},
		},
		{
			col: colBots,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "botId", Value: 1}}, Options: options.Index().SetName("botId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "handleLower", Value: 1}}, Options: options.Index().SetName("handleLower_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "active", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("active_created")},
			},
		},
		{
			col: colBotCommands,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "invocationId", Value: 1}}, Options: options.Index().SetName("invocationId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "botId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("bot_created")},
				{Keys: bson.D{{Key: "actorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("actor_created")},
			},
		},
		{
			col: colSyndicationItems,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "itemId", Value: 1}}, Options: options.Index().SetName("itemId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "scope", Value: 1}, {Key: "scopeRef", Value: 1}, {Key: "publishedAt", Value: -1}}, Options: options.Index().SetName("scope_ref_published")},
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
