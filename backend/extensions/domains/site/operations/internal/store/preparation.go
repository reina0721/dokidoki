package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colPlacements           = "site-placements"
	colContests             = "site-contests"
	colContestEntries       = "contest-entries"
	colContestRewardLedger  = "contest-reward-ledger"
	colEditorialDocs        = "site-editorial-docs"
	colSupportTickets       = "support-tickets"
	colSupportTicketMsgs    = "support-ticket-messages"
	colStatusHealthSamples  = "status-health-samples"
	colStatusIncidents      = "status-incidents"
	healthSampleTTLSeconds  = int32(30 * 24 * 60 * 60) // 30 days retention
)

// Preparation returns the database.setup@1 preparation registering all operations indexes.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "operations",
		Order:    166,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			db := docconn.Database(connection)
			if db == nil {
				return nil
			}
			return EnsureIndexes(ctx, db)
		},
	}
}

// EnsureIndexes creates all unique, query, and TTL indexes across the nine operations collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection(colPlacements).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("placement_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "enabled", Value: 1},
				{Key: "priority", Value: -1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("enabled_priority_updatedAt_idx"),
		},
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "partitionId", Value: 1},
				{Key: "enabled", Value: 1},
			},
			Options: options.Index().SetName("kind_partition_enabled_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colContests).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("contest_id_unique").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetName("contest_slug_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "startAt", Value: -1},
			},
			Options: options.Index().SetName("status_startAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colContestEntries).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("contest_entry_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "contestId", Value: 1},
				{Key: "workType", Value: 1},
				{Key: "workRef", Value: 1},
			},
			Options: options.Index().SetName("contest_work_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "contestId", Value: 1},
				{Key: "authorAccountId", Value: 1},
			},
			Options: options.Index().SetName("contest_author_idx"),
		},
		{
			Keys: bson.D{
				{Key: "contestId", Value: 1},
				{Key: "finalScore", Value: -1},
				{Key: "submittedAt", Value: 1},
			},
			Options: options.Index().SetName("contest_score_rank_idx"),
		},
		{
			Keys:    bson.D{{Key: "authorAccountId", Value: 1}},
			Options: options.Index().SetName("entry_authorAccountId_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colContestRewardLedger).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("reward_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "contestId", Value: 1},
				{Key: "entryId", Value: 1},
			},
			Options: options.Index().SetName("contest_entry_reward_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "contestId", Value: 1},
				{Key: "rank", Value: 1},
			},
			Options: options.Index().SetName("contest_rank_asc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colEditorialDocs).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("editorial_doc_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "docType", Value: 1},
				{Key: "slug", Value: 1},
				{Key: "locale", Value: 1},
			},
			Options: options.Index().
				SetName("docType_slug_locale_unique").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"slug": bson.M{"$gt": ""}}),
		},
		{
			Keys: bson.D{
				{Key: "docType", Value: 1},
				{Key: "published", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "publishedAt", Value: -1},
			},
			Options: options.Index().SetName("docType_published_pinned_publishedAt_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colSupportTickets).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("support_ticket_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("ticket_account_createdAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "priority", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("ticket_status_priority_updatedAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "assignee", Value: 1},
				{Key: "updatedAt", Value: -1},
			},
			Options: options.Index().SetName("ticket_assignee_updatedAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colSupportTicketMsgs).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("ticket_msg_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "ticketId", Value: 1},
				{Key: "createdAt", Value: 1},
			},
			Options: options.Index().SetName("ticket_msg_ticketId_createdAt_asc"),
		},
		{
			Keys:    bson.D{{Key: "authorAccountId", Value: 1}},
			Options: options.Index().SetName("ticket_msg_authorAccountId_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colStatusHealthSamples).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("health_sample_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "sampledAtTime", Value: 1}},
			Options: options.Index().
				SetName("health_sample_ttl").
				SetExpireAfterSeconds(healthSampleTTLSeconds),
		},
		{
			Keys: bson.D{
				{Key: "component", Value: 1},
				{Key: "sampledAt", Value: -1},
			},
			Options: options.Index().SetName("health_sample_component_sampledAt_desc"),
		},
		{
			Keys:    bson.D{{Key: "sampledAt", Value: -1}},
			Options: options.Index().SetName("health_sample_sampledAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colStatusIncidents).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "id", Value: 1}},
			Options: options.Index().SetName("incident_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "startedAt", Value: -1},
			},
			Options: options.Index().SetName("incident_status_startedAt_desc"),
		},
	}); err != nil {
		return err
	}

	return nil
}
