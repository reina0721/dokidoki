// Package store implements engine-agnostic datastore persistence and schema declaration
// for the six private collections strictly owned by domains.notifications.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	notificationsCollection        = "user-notifications"
	notificationCountersCollection = "user-notification-counters"
	notificationPrefsCollection    = "user-notification-prefs"
	webPushSubscriptionsCollection = "user-webpush-subscriptions"
	devicePushTokensCollection     = "user-device-push-tokens"
	digestStateCollection          = "notification-digest-state"
	systemBroadcastsCollection     = "notification-system-broadcasts"
)

// Schema declares collections and indexes exclusively owned by domains.notifications.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "notifications",
		Order:    26,
		Suborder: 1,
		Collections: []datastore.CollectionSpec{
			{
				Name:       notificationsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "notificationId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("notificationId")},
						Unique: true,
					},
					{
						Name: "notifications_recipient_updated_id",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("notificationId"),
						},
					},
					{
						Name: "notifications_recipient_category_updated_id",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.AscKey("category"),
							datastore.DescKey("updatedAt"),
							datastore.DescKey("notificationId"),
						},
					},
					{
						Name: "notifications_recipient_read_updated",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.AscKey("readAt"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "notifications_fold_lookup",
						Keys: []datastore.IndexKey{
							datastore.AscKey("recipientAccountId"),
							datastore.AscKey("eventType"),
							datastore.AscKey("targetKind"),
							datastore.AscKey("targetId"),
							datastore.AscKey("readAt"),
							datastore.DescKey("foldWindowEnd"),
						},
					},
					{
						Name: "notifications_broadcast_id",
						Keys: []datastore.IndexKey{
							datastore.AscKey("broadcastId"),
						},
					},
				},
			},
			{
				Name:       notificationCountersCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "accountId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
			{
				Name:       notificationPrefsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "accountId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
					{
						Name: "notification_prefs_digest_account",
						Keys: []datastore.IndexKey{
							datastore.AscKey("digestFrequency"),
							datastore.AscKey("accountId"),
						},
					},
				},
			},
			{
				Name:       webPushSubscriptionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "subscriptionId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("subscriptionId")},
						Unique: true,
					},
					{
						Name: "webpush_account_endpoint_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("endpoint"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:       devicePushTokensCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "deviceId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("deviceId")},
						Unique: true,
					},
					{
						Name: "device_push_account_platform_token_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("platform"),
							datastore.AscKey("token"),
						},
						Unique: true,
					},
				},
			},
			{
				Name:       digestStateCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "accountId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
			{
				Name:       systemBroadcastsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "broadcastId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("broadcastId")},
						Unique: true,
					},
					{
						Name: "system_broadcasts_created_desc",
						Keys: []datastore.IndexKey{datastore.DescKey("createdAt"), datastore.DescKey("broadcastId")},
					},
				},
			},
		},
	}
}
