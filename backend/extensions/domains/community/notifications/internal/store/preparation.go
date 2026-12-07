// Package store implements MongoDB persistence and index preparation for
// the six private collections strictly owned by domains.notifications.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	notificationsCollection        = "user-notifications"
	notificationCountersCollection = "user-notification-counters"
	notificationPrefsCollection    = "user-notification-prefs"
	webPushSubscriptionsCollection = "user-webpush-subscriptions"
	devicePushTokensCollection     = "user-device-push-tokens"
	digestStateCollection          = "notification-digest-state"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.notifications.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "notifications",
		Order:    26,
		Suborder: 1,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all unique and query-serving indexes for the six notifications collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	notifCol := db.Collection(notificationsCollection)
	if err := adapters.EnsureUniqueFields(ctx, notifCol, "notificationId"); err != nil {
		return err
	}
	if _, err := notifCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "updatedAt", Value: -1},
				{Key: "notificationId", Value: -1},
			},
			Options: options.Index().SetName("notifications_recipient_updated_id"),
		},
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "category", Value: 1},
				{Key: "updatedAt", Value: -1},
				{Key: "notificationId", Value: -1},
			},
			Options: options.Index().SetName("notifications_recipient_category_updated_id"),
		},
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "readAt", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("notifications_recipient_read_updated"),
		},
		{
			Keys: bson.D{
				{Key: "recipientAccountId", Value: 1},
				{Key: "eventType", Value: 1},
				{Key: "targetKind", Value: 1},
				{Key: "targetId", Value: 1},
				{Key: "readAt", Value: 1},
				{Key: "foldWindowEnd", Value: -1},
			},
			Options: options.Index().SetName("notifications_fold_lookup"),
		},
	}); err != nil {
		return err
	}

	countersCol := db.Collection(notificationCountersCollection)
	if err := adapters.EnsureUniqueFields(ctx, countersCol, "accountId"); err != nil {
		return err
	}

	prefsCol := db.Collection(notificationPrefsCollection)
	if err := adapters.EnsureUniqueFields(ctx, prefsCol, "accountId"); err != nil {
		return err
	}
	if _, err := prefsCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "digestFrequency", Value: 1},
			{Key: "accountId", Value: 1},
		},
		Options: options.Index().SetName("notification_prefs_digest_account"),
	}); err != nil {
		return err
	}

	webPushCol := db.Collection(webPushSubscriptionsCollection)
	if err := adapters.EnsureUniqueFields(ctx, webPushCol, "subscriptionId"); err != nil {
		return err
	}
	if _, err := webPushCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "accountId", Value: 1},
			{Key: "endpoint", Value: 1},
		},
		Options: options.Index().SetName("webpush_account_endpoint_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	deviceCol := db.Collection(devicePushTokensCollection)
	if err := adapters.EnsureUniqueFields(ctx, deviceCol, "deviceId"); err != nil {
		return err
	}
	if _, err := deviceCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "accountId", Value: 1},
			{Key: "platform", Value: 1},
			{Key: "token", Value: 1},
		},
		Options: options.Index().SetName("device_push_account_platform_token_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	digestCol := db.Collection(digestStateCollection)
	if err := adapters.EnsureUniqueFields(ctx, digestCol, "accountId"); err != nil {
		return err
	}

	return nil
}
