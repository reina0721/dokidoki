// Package store persists durable background jobs and recurring schedules.
package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	JobsCollection      = "background-jobs"
	SchedulesCollection = "background-job-schedules"
)

// Preparation returns the document-store setup contribution creating durable job indexes.
func Preparation() docconn.Preparation {
	return docconn.Preparation{
		ID:       "jobs",
		Order:    5,
		Suborder: 0,
		Ensure:   EnsureIndexes,
	}
}

// EnsureIndexes creates all required indexes on background-jobs and background-job-schedules.
func EnsureIndexes(ctx context.Context, connection docconn.Connection) error {
	db, err := primaryMajorityDatabase(connection)
	if err != nil {
		return err
	}
	ctx = independent(ctx)

	jobsCol := db.Collection(JobsCollection)
	jobIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "jobId", Value: 1}},
			Options: options.Index().SetName("background_jobs_job_id_unique").SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: "queue", Value: 1},
				{Key: "status", Value: 1},
				{Key: "runAt", Value: 1},
				{Key: "priority", Value: -1},
			},
			Options: options.Index().SetName("background_jobs_queue_status_run_priority"),
		},
		{
			Keys: bson.D{{Key: "dedupeKey", Value: 1}},
			Options: options.Index().
				SetName("background_jobs_active_dedupe_unique").
				SetUnique(true).
				SetPartialFilterExpression(bson.D{
					{Key: "dedupeKey", Value: bson.D{{Key: "$type", Value: "string"}}},
					{Key: "status", Value: bson.D{{Key: "$in", Value: bson.A{string(jobs.StatePending), string(jobs.StateRunning)}}}},
				}),
		},
		{
			Keys: bson.D{
				{Key: "status", Value: 1},
				{Key: "leaseUntil", Value: 1},
			},
			Options: options.Index().SetName("background_jobs_lease_expiry"),
		},
	}
	if _, err := jobsCol.Indexes().CreateMany(ctx, jobIndexes); err != nil {
		return err
	}

	schedulesCol := db.Collection(SchedulesCollection)
	scheduleIndexes := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "scheduleId", Value: 1}},
			Options: options.Index().SetName("background_job_schedules_id_unique").SetUnique(true),
		},
	}
	_, err = schedulesCol.Indexes().CreateMany(ctx, scheduleIndexes)
	return err
}
