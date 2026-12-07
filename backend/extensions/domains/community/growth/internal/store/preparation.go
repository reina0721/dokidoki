package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colAccounts       = "growth-accounts"
	colExpLedger      = "growth-exp-ledger"
	colDailyExp       = "growth-daily-exp"
	colQuizQuestions  = "growth-quiz-questions"
	colQuizSessions   = "growth-quiz-sessions"
	colCheckins       = "growth-checkins"
	colTaskDefs       = "growth-task-defs"
	colTaskProgress   = "growth-task-progress"
	colCoinAccounts   = "growth-coin-accounts"
	colCoinJournal    = "growth-coin-journal"
	colFanclubs       = "growth-fanclubs"
	colFanclubMembers = "growth-fanclub-members"
	colAnnualReports  = "growth-annual-reports"
)

// Preparation returns the database.setup@1 preparation registering all growth indexes.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "growth",
		Order:    59,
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

// EnsureIndexes creates all unique and query indexes across the thirteen growth collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if _, err := db.Collection(colAccounts).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "accountId", Value: 1}},
			Options: options.Index().SetName("accountId_unique").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "uid", Value: 1}},
			Options: options.Index().SetName("uid_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colExpLedger).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "eventId", Value: 1}},
			Options: options.Index().SetName("eventId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "eventId", Value: -1},
			},
			Options: options.Index().SetName("account_createdAt_eventId_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "action", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("account_action_createdAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colDailyExp).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "accountId", Value: 1},
			{Key: "dayKey", Value: 1},
			{Key: "action", Value: 1},
		},
		Options: options.Index().SetName("account_day_action_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colQuizQuestions).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "questionId", Value: 1}},
			Options: options.Index().SetName("questionId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "category", Value: 1},
				{Key: "active", Value: 1},
			},
			Options: options.Index().SetName("category_active_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colQuizSessions).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "sessionId", Value: 1}},
			Options: options.Index().SetName("sessionId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "startedAt", Value: -1},
			},
			Options: options.Index().SetName("account_startedAt_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "passed", Value: 1},
				{Key: "submittedAt", Value: -1},
			},
			Options: options.Index().SetName("account_passed_submittedAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colCheckins).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "dayKey", Value: 1},
			},
			Options: options.Index().SetName("account_dayKey_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "monthKey", Value: 1},
				{Key: "dayKey", Value: 1},
			},
			Options: options.Index().SetName("account_month_day_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colTaskDefs).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "taskId", Value: 1}},
			Options: options.Index().SetName("taskId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "kind", Value: 1},
				{Key: "active", Value: 1},
			},
			Options: options.Index().SetName("kind_active_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colTaskProgress).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "taskId", Value: 1},
				{Key: "periodKey", Value: 1},
			},
			Options: options.Index().SetName("account_task_period_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "periodKey", Value: 1},
			},
			Options: options.Index().SetName("account_period_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colCoinAccounts).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "accountId", Value: 1}},
		Options: options.Index().SetName("coin_accountId_unique").SetUnique(true),
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colCoinJournal).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "entryId", Value: 1}},
			Options: options.Index().SetName("entryId_unique").SetUnique(true),
		},
		{
			Keys: bson.D{{Key: "idempotencyKey", Value: 1}},
			Options: options.Index().
				SetName("idempotencyKey_unique").
				SetUnique(true).
				SetPartialFilterExpression(bson.M{"idempotencyKey": bson.M{"$gt": ""}}),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "createdAt", Value: -1},
				{Key: "entryId", Value: -1},
			},
			Options: options.Index().SetName("account_createdAt_entryId_desc"),
		},
		{
			Keys: bson.D{
				{Key: "accountId", Value: 1},
				{Key: "reason", Value: 1},
				{Key: "createdAt", Value: -1},
			},
			Options: options.Index().SetName("account_reason_createdAt_desc"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colFanclubs).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "creatorAccountId", Value: 1}},
			Options: options.Index().SetName("creatorAccountId_unique").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "creatorUid", Value: 1}},
			Options: options.Index().SetName("creatorUid_idx"),
		},
	}); err != nil {
		return err
	}

	if _, err := db.Collection(colFanclubMembers).Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "creatorAccountId", Value: 1},
				{Key: "memberAccountId", Value: 1},
			},
			Options: options.Index().SetName("creator_member_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "memberAccountId", Value: 1},
				{Key: "equipped", Value: 1},
			},
			Options: options.Index().SetName("member_equipped_idx"),
		},
		{
			Keys: bson.D{
				{Key: "memberAccountId", Value: 1},
				{Key: "intimacy", Value: -1},
			},
			Options: options.Index().SetName("member_intimacy_desc"),
		},
	}); err != nil {
		return err
	}

	_, err := db.Collection(colAnnualReports).Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{
			{Key: "accountId", Value: 1},
			{Key: "year", Value: 1},
		},
		Options: options.Index().SetName("account_year_unique").SetUnique(true),
	})
	return err
}
