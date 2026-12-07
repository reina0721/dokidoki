// Package store implements MongoDB persistence, index preparation, and asset-use scanning for domains.circles.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	circlesCollection           = "circles"
	circleMembersCollection     = "circle-members"
	circleJoinRequestCollection = "circle-join-requests"
	circleInvitesCollection     = "circle-invites"
	circleFlairsCollection      = "circle-flairs"
	circlePostsCollection       = "circle-posts"
	removedPostsCollection      = "removed-circle-posts"
	circleBansCollection        = "circle-bans"
	circleModLogsCollection     = "circle-mod-logs"
	circleCheckinsCollection    = "circle-checkins"
)

// Preparation declares MongoDB collections and indexes exclusively owned by domains.circles.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "circles",
		Order:    25,
		Suborder: 4,
		Ensure: func(ctx context.Context, connection docconn.Connection) error {
			return EnsureIndexes(ctx, docconn.Database(connection))
		},
	}
}

// EnsureIndexes installs all unique and query-serving compound indexes across the ten circles collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	adapters := docconn.Adapters{}

	circlesCol := db.Collection(circlesCollection)
	if err := adapters.EnsureUniqueFields(ctx, circlesCol, "circleId", "slug"); err != nil {
		return err
	}
	if _, err := circlesCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "joinMode", Value: 1},
				{Key: "category", Value: 1},
				{Key: "memberCount", Value: -1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circles_browse_popular"),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "joinMode", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "circleId", Value: -1},
			},
			Options: options.Index().SetName("circles_browse_latest"),
		},
		{
			Keys: bson.D{
				{Key: "ownerAccountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circles_owner_created"),
		},
	}); err != nil {
		return err
	}

	membersCol := db.Collection(circleMembersCollection)
	if _, err := membersCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "accountId", Value: 1},
			},
			Options: options.Index().SetName("circle_members_circle_account_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "uid", Value: 1},
			},
			Options: options.Index().SetName("circle_members_circle_uid_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "joinedAt", Value: -1},
			},
			Options: options.Index().SetName("circle_members_account_joined"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "role", Value: 1},
				{Key: "joinedAt", Value: 1},
			},
			Options: options.Index().SetName("circle_members_circle_role"),
		},
	}); err != nil {
		return err
	}

	reqCol := db.Collection(circleJoinRequestCollection)
	if err := adapters.EnsureUniqueFields(ctx, reqCol, "requestId"); err != nil {
		return err
	}
	if _, err := reqCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "status", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circle_join_requests_circle_status_created"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "accountId", Value: 1},
				{Key: "status", Value: 1},
			},
			Options: options.Index().SetName("circle_join_requests_circle_account_status"),
		},
	}); err != nil {
		return err
	}

	invitesCol := db.Collection(circleInvitesCollection)
	if err := adapters.EnsureUniqueFields(ctx, invitesCol, "inviteId"); err != nil {
		return err
	}
	if _, err := invitesCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "circleId", Value: 1},
			{Key: "code", Value: 1},
		},
		Options: options.Index().SetName("circle_invites_circle_code_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	flairsCol := db.Collection(circleFlairsCollection)
	if err := adapters.EnsureUniqueFields(ctx, flairsCol, "flairId"); err != nil {
		return err
	}
	if _, err := flairsCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "circleId", Value: 1},
			{Key: "sortOrder", Value: 1},
			{Key: "createdAt", Value: 1},
		},
		Options: options.Index().SetName("circle_flairs_circle_order"),
	}); err != nil {
		return err
	}

	postsCol := db.Collection(circlePostsCollection)
	if err := adapters.EnsureUniqueFields(ctx, postsCol, "postId"); err != nil {
		return err
	}
	if _, err := postsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "lastRepliedAt", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_pinned_last_replied"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_pinned_created"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "hotScore", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_pinned_hot"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "essence", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_essence_created"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "flairId", Value: 1},
				{Key: "pinned", Value: -1},
				{Key: "lastRepliedAt", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_flair_pinned_last_replied"),
		},
		{
			Keys: bson.D{
				{Key: "authorAccountId", Value: 1},
				{Key: "status", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "postId", Value: -1},
			},
			Options: options.Index().SetName("circle_posts_author_status_created"),
		},
	}); err != nil {
		return err
	}

	removedCol := db.Collection(removedPostsCollection)
	if err := adapters.EnsureUniqueFields(ctx, removedCol, "postId"); err != nil {
		return err
	}
	if _, err := removedCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "circleId", Value: 1},
			{Key: "removedAt", Value: -1},
		},
		Options: options.Index().SetName("removed_circle_posts_circle_removed"),
	}); err != nil {
		return err
	}

	bansCol := db.Collection(circleBansCollection)
	if err := adapters.EnsureUniqueFields(ctx, bansCol, "banId"); err != nil {
		return err
	}
	if _, err := bansCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "accountId", Value: 1},
			},
			Options: options.Index().SetName("circle_bans_circle_account_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "uid", Value: 1},
			},
			Options: options.Index().SetName("circle_bans_circle_uid"),
		},
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circle_bans_circle_created"),
		},
	}); err != nil {
		return err
	}

	logsCol := db.Collection(circleModLogsCollection)
	if err := adapters.EnsureUniqueFields(ctx, logsCol, "logId"); err != nil {
		return err
	}
	if _, err := logsCol.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "circleId", Value: 1},
			{Key: "createdAt", Value: -1},
			{Key: "logId", Value: -1},
		},
		Options: options.Index().SetName("circle_mod_logs_circle_created"),
	}); err != nil {
		return err
	}

	checkinsCol := db.Collection(circleCheckinsCollection)
	if _, err := checkinsCol.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "circleId", Value: 1},
				{Key: "accountId", Value: 1},
				{Key: "dayKey", Value: 1},
			},
			Options: options.Index().SetName("circle_checkins_unique_day").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("circle_checkins_account_created"),
		},
	}); err != nil {
		return err
	}

	return nil
}
