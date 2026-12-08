// Package store implements engine-agnostic datastore persistence, schema
// declaration, and bounded L1 caching for domains.analytics.
package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	EventsCollection       = "site-bi-events"
	DailyCollection        = "site-bi-daily"
	CohortsCollection      = "site-bi-cohorts"
	ActiveActorsCollection = "site-bi-active-actors"

	defaultEventTTL       = 35 * 24 * time.Hour
	defaultActiveActorTTL = 90 * 24 * time.Hour
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.analytics.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "analytics",
		Order:    170,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       EventsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:        "site_bi_events_occurred_ttl",
						Keys:        []datastore.IndexKey{datastore.AscKey("occurredAt")},
						ExpireAfter: defaultEventTTL,
					},
					{
						Name: "site_bi_events_day_cat_metric",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.AscKey("category"),
							datastore.AscKey("metric"),
						},
					},
					{
						Name: "site_bi_events_day_occurred",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.DescKey("occurredAt"),
						},
					},
				},
			},
			{
				Name:       DailyCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "site_bi_daily_day_key_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("dayKey")},
						Unique: true,
					},
				},
			},
			{
				Name:       CohortsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "site_bi_cohorts_cohort_day_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("cohortDay")},
						Unique: true,
					},
				},
			},
			{
				Name:       ActiveActorsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "site_bi_active_actors_day_hash_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.AscKey("accountHash"),
						},
						Unique: true,
					},
					{
						Name: "site_bi_active_actors_hash_day",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountHash"),
							datastore.AscKey("dayKey"),
						},
					},
					{
						Name: "site_bi_active_actors_day_new",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.AscKey("isNewUser"),
						},
					},
					{
						Name: "site_bi_active_actors_day_creator",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.AscKey("isCreator"),
						},
					},
					{
						Name:        "site_bi_active_actors_seen_ttl",
						Keys:        []datastore.IndexKey{datastore.AscKey("seenAt")},
						ExpireAfter: defaultActiveActorTTL,
					},
				},
			},
		},
	}
}
