// Package store implements MongoDB persistence, index preparation, and asset-use
// scanning for the private collections owned by domains.topics.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	topicsCollection         = "community-topics"
	timelineEventsCollection = "topic-timeline-events"
	workLinksCollection      = "topic-work-links"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.topics.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "topics",
		Order:    25,
		Suborder: 6,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all unique and query-serving compound indexes across the three topics collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	topicsCol := db.Collection(topicsCollection)
	if err := adapters.EnsureUniqueFields(ctx, topicsCol, "topicId", "normalizedName"); err != nil {
		return err
	}
	if _, err := topicsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "hotScore", Value: -1}},
			Options: options.Index().SetName("community_topics_hot_score"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "workCount", Value: -1},
			},
			Options: options.Index().SetName("community_topics_status_work_count"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "category", Value: 1},
				{Key: "hotScore", Value: -1},
			},
			Options: options.Index().SetName("community_topics_status_category_hot"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("community_topics_status_created"),
		},
	}); err != nil {
		return err
	}

	timelineCol := db.Collection(timelineEventsCollection)
	if err := adapters.EnsureUniqueFields(ctx, timelineCol, "eventId"); err != nil {
		return err
	}
	if _, err := timelineCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "topicId", Value: 1},
			{Key: "occurredAt", Value: -1},
			{Key: "sortOrder", Value: 1},
		},
		Options: options.Index().SetName("topic_timeline_events_topic_occurred_order"),
	}); err != nil {
		return err
	}

	linksCol := db.Collection(workLinksCollection)
	if _, err := linksCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "topicId", Value: 1},
				{Key: "workKind", Value: 1},
				{Key: "workId", Value: 1},
			},
			Options: options.Index().SetName("topic_work_links_unique_work").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "topicId", Value: 1},
				{Key: "hotScore", Value: -1},
			},
			Options: options.Index().SetName("topic_work_links_topic_hot"),
		},
		{
			Keys: bson.D{
				{Key: "topicId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("topic_work_links_topic_created"),
		},
		{
			Keys: bson.D{
				{Key: "topicId", Value: 1},
				{Key: "workKind", Value: 1},
				{Key: "hotScore", Value: -1},
			},
			Options: options.Index().SetName("topic_work_links_topic_kind_hot"),
		},
		{
			Keys: bson.D{
				{Key: "topicId", Value: 1},
				{Key: "workKind", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("topic_work_links_topic_kind_created"),
		},
	}); err != nil {
		return err
	}

	return nil
}
