package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colWebhooks          = "openplatform-webhooks"
	colWebhookDeliveries = "openplatform-webhook-deliveries"
	colBots              = "openplatform-bots"
	colBotCommands       = "openplatform-bot-commands"
	colSyndicationItems  = "openplatform-syndication-items"
)

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name: colWebhooks,
			Indexes: []datastore.IndexSpec{
				{Name: "owner_quota_slot", Keys: []datastore.IndexKey{datastore.AscKey("ownerType"), datastore.AscKey("ownerId"), datastore.AscKey("quotaSlot")}, Unique: true, PartialFilter: datastore.Exists("quotaSlot", true)},
				{Name: "webhookId_unique", Keys: []datastore.IndexKey{datastore.AscKey("webhookId")}, Unique: true},
				{Name: "owner_created", Keys: []datastore.IndexKey{datastore.AscKey("ownerType"), datastore.AscKey("ownerId"), datastore.DescKey("createdAt")}},
				{Name: "creator_created", Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colWebhookDeliveries,
			Indexes: []datastore.IndexSpec{
				{Name: "deliveryId_unique", Keys: []datastore.IndexKey{datastore.AscKey("deliveryId")}, Unique: true},
				{Name: "webhook_created", Keys: []datastore.IndexKey{datastore.AscKey("webhookId"), datastore.DescKey("createdAt")}},
				{Name: "status_nextRetry", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("nextRetryAt")}},
			},
		},
		{
			Name: colBots,
			Indexes: []datastore.IndexSpec{
				{Name: "botId_unique", Keys: []datastore.IndexKey{datastore.AscKey("botId")}, Unique: true},
				{Name: "handleLower_unique", Keys: []datastore.IndexKey{datastore.AscKey("handleLower")}, Unique: true},
				{Name: "active_created", Keys: []datastore.IndexKey{datastore.AscKey("active"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colBotCommands,
			Indexes: []datastore.IndexSpec{
				{Name: "invocationId_unique", Keys: []datastore.IndexKey{datastore.AscKey("invocationId")}, Unique: true},
				{Name: "bot_created", Keys: []datastore.IndexKey{datastore.AscKey("botId"), datastore.DescKey("createdAt")}},
				{Name: "actor_created", Keys: []datastore.IndexKey{datastore.AscKey("actorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name: colSyndicationItems,
			Indexes: []datastore.IndexSpec{
				{Name: "itemId_unique", Keys: []datastore.IndexKey{datastore.AscKey("itemId")}, Unique: true},
				{Name: "scope_ref_published", Keys: []datastore.IndexKey{datastore.AscKey("scope"), datastore.AscKey("scopeRef"), datastore.DescKey("publishedAt")}},
			},
		},
	}
}
