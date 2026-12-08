// Package store implements engine-agnostic datastore persistence, schema declaration,
// and asset-use scanning for the private collections owned by domains.topics.
package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	topicsCollection         = "community-topics"
	timelineEventsCollection = "topic-timeline-events"
	workLinksCollection      = "topic-work-links"
)

// Schema declares collections and indexes exclusively owned by domains.topics.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "topics",
		Order:    25,
		Suborder: 6,
		Collections: []datastore.CollectionSpec{
			{
				Name:       topicsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "topicId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("topicId")},
						Unique: true,
					},
					{
						Name:   "normalizedName_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("normalizedName")},
						Unique: true,
					},
					{
						Name: "community_topics_hot_score",
						Keys: []datastore.IndexKey{datastore.DescKey("hotScore")},
					},
					{
						Name: "community_topics_status_work_count",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("workCount"),
						},
					},
					{
						Name: "community_topics_status_category_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("category"),
							datastore.DescKey("hotScore"),
						},
					},
					{
						Name: "community_topics_status_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name:       timelineEventsCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "eventId_1",
						Keys:   []datastore.IndexKey{datastore.AscKey("eventId")},
						Unique: true,
					},
					{
						Name: "topic_timeline_events_topic_occurred_order",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.DescKey("occurredAt"),
							datastore.AscKey("sortOrder"),
						},
					},
				},
			},
			{
				Name:       workLinksCollection,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "topic_work_links_unique_work",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.AscKey("workKind"),
							datastore.AscKey("workId"),
						},
						Unique: true,
					},
					{
						Name: "topic_work_links_topic_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.DescKey("hotScore"),
						},
					},
					{
						Name: "topic_work_links_topic_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "topic_work_links_topic_kind_hot",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.AscKey("workKind"),
							datastore.DescKey("hotScore"),
						},
					},
					{
						Name: "topic_work_links_topic_kind_created",
						Keys: []datastore.IndexKey{
							datastore.AscKey("topicId"),
							datastore.AscKey("workKind"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
		},
	}
}
