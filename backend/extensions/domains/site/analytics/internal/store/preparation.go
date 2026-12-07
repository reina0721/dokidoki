// Package store implements MongoDB persistence, index preparation, and bounded
// L1 caching for domains.analytics.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	EventsCollection       = "site-bi-events"
	DailyCollection        = "site-bi-daily"
	CohortsCollection      = "site-bi-cohorts"
	ActiveActorsCollection = "site-bi-active-actors"

	defaultEventTTLSeconds       int32 = 35 * 86400
	defaultActiveActorTTLSeconds int32 = 90 * 86400
)

// Preparation declares MongoDB collections and indexes owned by domains.analytics.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "analytics",
		Order:    170,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs TTL, uniqueness, and range-scan indexes on all four BI collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	eventIndexes := []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "occurredAt", Value: 1}},
			Options: options.Index().
				SetName("site_bi_events_occurred_ttl").
				SetExpireAfterSeconds(defaultEventTTLSeconds),
		},
		{
			Keys: bson.D{
				{Key: "dayKey", Value: 1},
				{Key: "category", Value: 1},
				{Key: "metric", Value: 1},
			},
			Options: options.Index().SetName("site_bi_events_day_cat_metric"),
		},
		{
			Keys: bson.D{
				{Key: "dayKey", Value: 1},
				{Key: "occurredAt", Value: -1},
			},
			Options: options.Index().SetName("site_bi_events_day_occurred"),
		},
	}
	if _, err := db.Collection(EventsCollection).Indexes().CreateMany(ctx, eventIndexes); err != nil {
		return err
	}

	if err := adapters.EnsureUniqueFields(ctx, db.Collection(DailyCollection), "dayKey"); err != nil {
		return err
	}

	if err := adapters.EnsureUniqueFields(ctx, db.Collection(CohortsCollection), "cohortDay"); err != nil {
		return err
	}

	actorIndexes := []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "dayKey", Value: 1},
				{Key: "accountHash", Value: 1},
			},
			Options: options.Index().
				SetName("site_bi_active_actors_day_hash_unique").
				SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountHash", Value: 1},
				{Key: "dayKey", Value: 1},
			},
			Options: options.Index().SetName("site_bi_active_actors_hash_day"),
		},
		{
			Keys: bson.D{
				{Key: "dayKey", Value: 1},
				{Key: "isNewUser", Value: 1},
			},
			Options: options.Index().SetName("site_bi_active_actors_day_new"),
		},
		{
			Keys: bson.D{
				{Key: "dayKey", Value: 1},
				{Key: "isCreator", Value: 1},
			},
			Options: options.Index().SetName("site_bi_active_actors_day_creator"),
		},
		{
			Keys: bson.D{{Key: "seenAt", Value: 1}},
			Options: options.Index().
				SetName("site_bi_active_actors_seen_ttl").
				SetExpireAfterSeconds(defaultActiveActorTTLSeconds),
		},
	}
	if _, err := db.Collection(ActiveActorsCollection).Indexes().CreateMany(ctx, actorIndexes); err != nil {
		return err
	}
	return nil
}
