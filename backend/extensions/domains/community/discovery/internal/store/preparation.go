// Package store implements MongoDB persistence, index preparation, and partition seeding for domains.discovery.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	partitionsCollection      = "channel-partitions"
	itemsCollection           = "discovery-items"
	interactionsCollection    = "discovery-interactions"
	exposuresCollection       = "discovery-exposures"
	negativeSignalsCollection = "user-negative-signals"
	rankingsCollection        = "discovery-rankings"
	hourlySnapshotsCollection = "discovery-hourly-snapshots"
	weeklyPicksCollection     = "discovery-weekly-picks"
	geoItemsCollection        = "discovery-geo-items"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.discovery.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "discovery",
		Order:    25,
		Suborder: 5,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all unique, query-serving, and TTL indexes across the nine discovery collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	partCol := db.Collection(partitionsCollection)
	if err := adapters.EnsureUniqueFields(ctx, partCol, "slug"); err != nil {
		return err
	}
	if _, err := partCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "parentSlug", Value: 1},
				{Key: "sortOrder", Value: 1},
				{Key: "slug", Value: 1},
			},
			Options: options.Index().SetName("channel_partitions_parent_order"),
		},
		{
			Keys: bson.D{
				{Key: "visible", Value: 1},
				{Key: "level", Value: 1},
				{Key: "sortOrder", Value: 1},
			},
			Options: options.Index().SetName("channel_partitions_visible_level_order"),
		},
	}); err != nil {
		return err
	}

	itemsCol := db.Collection(itemsCollection)
	if err := adapters.EnsureUniqueFields(ctx, itemsCol, "itemKey"); err != nil {
		return err
	}
	if _, err := itemsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "targetId", Value: 1},
			},
			Options: options.Index().SetName("discovery_items_kind_target_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "partition", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_items_status_partition_published"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "kind", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_items_status_kind_published"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "authorFollowers", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_items_cold_start_pool"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "hotScore", Value: -1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_items_status_hot"),
		},
		{
			Keys: bson.D{
				{Key: "tags", Value: 1},
				{Key: "status", Value: 1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_items_tags_status"),
		},
	}); err != nil {
		return err
	}

	interCol := db.Collection(interactionsCollection)
	if _, err := interCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_interactions_account_created"),
		},
		{
			Keys: bson.D{
				{Key: "itemKey", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_interactions_item_created"),
		},
	}); err != nil {
		return err
	}

	expCol := db.Collection(exposuresCollection)
	if _, err := expCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "itemKey", Value: 1},
			},
			Options: options.Index().SetName("discovery_exposures_account_item_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "servedAt", Value: -1},
			},
			Options: options.Index().SetName("discovery_exposures_account_served"),
		},
		{
			Keys:    bson.D{{Key: "expiresAtDate", Value: 1}},
			Options: options.Index().SetName("discovery_exposures_ttl").SetExpireAfterSeconds(0),
		},
	}); err != nil {
		return err
	}

	negCol := db.Collection(negativeSignalsCollection)
	if err := adapters.EnsureUniqueFields(ctx, negCol, "feedbackId"); err != nil {
		return err
	}
	if _, err := negCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("user_negative_signals_account_created"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "action", Value: 1},
			},
			Options: options.Index().SetName("user_negative_signals_account_action"),
		},
	}); err != nil {
		return err
	}

	rankCol := db.Collection(rankingsCollection)
	if _, err := rankCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "board", Value: 1},
				{Key: "partition", Value: 1},
				{Key: "rank", Value: 1},
			},
			Options: options.Index().SetName("discovery_rankings_board_part_rank_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "board", Value: 1},
				{Key: "partition", Value: 1},
				{Key: "score", Value: -1},
			},
			Options: options.Index().SetName("discovery_rankings_board_part_score"),
		},
	}); err != nil {
		return err
	}

	snapCol := db.Collection(hourlySnapshotsCollection)
	if _, err := snapCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "itemKey", Value: 1},
				{Key: "hourBucket", Value: -1},
			},
			Options: options.Index().SetName("discovery_hourly_snapshots_item_hour_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "hourBucket", Value: -1},
				{Key: "velocityScore", Value: -1},
			},
			Options: options.Index().SetName("discovery_hourly_snapshots_hour_velocity"),
		},
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "partition", Value: 1},
				{Key: "hourBucket", Value: -1},
				{Key: "velocityScore", Value: -1},
			},
			Options: options.Index().SetName("discovery_hourly_snapshots_filter_velocity"),
		},
	}); err != nil {
		return err
	}

	picksCol := db.Collection(weeklyPicksCollection)
	if err := adapters.EnsureUniqueFields(ctx, picksCol, "issueNumber"); err != nil {
		return err
	}
	if _, err := picksCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "status", Value: 1},
			{Key: "issueNumber", Value: -1},
		},
		Options: options.Index().SetName("discovery_weekly_picks_status_issue"),
	}); err != nil {
		return err
	}

	geoCol := db.Collection(geoItemsCollection)
	if err := adapters.EnsureUniqueFields(ctx, geoCol, "geoItemId"); err != nil {
		return err
	}
	if _, err := geoCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "geohash4", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_h4_created"),
		},
		{
			Keys:    bson.D{{Key: "geohash5", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_h5_created"),
		},
		{
			Keys:    bson.D{{Key: "geohash6", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_h6_created"),
		},
		{
			Keys:    bson.D{{Key: "geohash9", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_h9_created"),
		},
		{
			Keys:    bson.D{{Key: "cityCode", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_city_created"),
		},
		{
			Keys:    bson.D{{Key: "authorAccountId", Value: 1}, {Key: "createdAt", Value: -1}},
			Options: options.Index().SetName("discovery_geo_items_author_created"),
		},
	}); err != nil {
		return err
	}

	return nil
}
