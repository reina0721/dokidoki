// Package store implements engine-agnostic datastore persistence, schema declaration,
// and partition seeding for domains.discovery.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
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

// Schema declares collections and indexes exclusively owned by domains.discovery.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "discovery",
		Order:    25,
		Suborder: 5,
		Collections: []datastore.CollectionSpec{
			{
				Name:       partitionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "slug_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("slug")},
						Unique: true,
					},
					{
						Name: "channel_partitions_parent_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("parentSlug"),
							datastore.AscKey("sortOrder"),
							datastore.AscKey("slug"),
						},
					},
					{
						Name: "channel_partitions_visible_level_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("visible"),
							datastore.AscKey("level"),
							datastore.AscKey("sortOrder"),
						},
					},
				},
			},
			{
				Name:       itemsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "itemKey_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("itemKey")},
						Unique: true,
					},
					{
						Name: "discovery_items_kind_target_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.AscKey("targetId"),
						},
						Unique: true,
					},
					{
						Name: "discovery_items_status_partition_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("partition"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "discovery_items_status_kind_published",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("kind"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "discovery_items_cold_start_pool",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("authorFollowers"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "discovery_items_status_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("hotScore"),
							datastore.DescKey("publishedAt"),
						},
					},
					{
						Name: "discovery_items_tags_status",
						Keys: []datastore.IndexKey{
							datastore.MultikeyKey("tags"),
							datastore.AscKey("status"),
							datastore.DescKey("publishedAt"),
						},
					},
				},
			},
			{
				Name:       interactionsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "discovery_interactions_account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_interactions_item_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("itemKey"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:        exposuresCollection,
				PrimaryKey:  "_id",
				RetentionAt: "expiresAtDate",
				Indexes: []datastore.IndexSpec{
					{
						Name: "discovery_exposures_account_item_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("itemKey"),
						},
						Unique: true,
					},
					{
						Name: "discovery_exposures_account_served",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("servedAt"),
						},
					},
				},
			},
			{
				Name:       negativeSignalsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "feedbackId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("feedbackId")},
						Unique: true,
					},
					{
						Name: "user_negative_signals_account_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "user_negative_signals_account_action",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("action"),
						},
					},
				},
			},
			{
				Name:       rankingsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "discovery_rankings_board_part_rank_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("board"),
							datastore.AscKey("partition"),
							datastore.AscKey("rank"),
						},
						Unique: true,
					},
					{
						Name: "discovery_rankings_board_part_score",
						Keys: []datastore.IndexKey{
							datastore.AscKey("board"),
							datastore.AscKey("partition"),
							datastore.DescKey("score"),
						},
					},
				},
			},
			{
				Name:       hourlySnapshotsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "discovery_hourly_snapshots_item_hour_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("itemKey"),
							datastore.DescKey("hourBucket"),
						},
						Unique: true,
					},
					{
						Name: "discovery_hourly_snapshots_hour_velocity",
						Keys: []datastore.IndexKey{
							datastore.DescKey("hourBucket"),
							datastore.DescKey("velocityScore"),
						},
					},
					{
						Name: "discovery_hourly_snapshots_filter_velocity",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.AscKey("partition"),
							datastore.DescKey("hourBucket"),
							datastore.DescKey("velocityScore"),
						},
					},
				},
			},
			{
				Name:       weeklyPicksCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "issueNumber_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("issueNumber")},
						Unique: true,
					},
					{
						Name: "discovery_weekly_picks_status_issue",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("issueNumber"),
						},
					},
				},
			},
			{
				Name:       geoItemsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "geoItemId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("geoItemId")},
						Unique: true,
					},
					{
						Name: "discovery_geo_items_h4_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("geohash4"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_geo_items_h5_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("geohash5"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_geo_items_h6_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("geohash6"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_geo_items_h9_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("geohash9"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_geo_items_city_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("cityCode"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "discovery_geo_items_author_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("authorAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
