package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colDrafts                = "studio-drafts"
	colDraftVersions         = "studio-draft-versions"
	colSchedules             = "studio-schedules"
	colSourceReplacements    = "studio-source-replacements"
	colCoverExperiments      = "studio-cover-experiments"
	colWatermarkTemplates    = "studio-watermark-templates"
	colBlockedWords          = "studio-blocked-words"
	colInteractionItems      = "studio-interaction-items"
	colDailyMetrics          = "studio-daily-metrics"
	colWorkFunnels           = "studio-work-funnels"
	colAudienceProfiles      = "studio-audience-profiles"
	colReportExports         = "studio-report-exports"
	colCopyrightDeclarations = "studio-copyright-declarations"
	colFingerprints          = "studio-fingerprints"
	colCollisionAlerts       = "studio-collision-alerts"
	colDMCAClaims            = "studio-dmca-claims"
)

// EnsureIndexes installs unique and read-path indexes across all 16 studio collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colDrafts,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "draftId", Value: 1}}, Options: options.Index().SetName("draftId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "kind", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("author_kind_updated")},
			},
		},
		{
			col: colDraftVersions,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "draftId", Value: 1}, {Key: "versionNumber", Value: -1}}, Options: options.Index().SetName("draft_version_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("author_created")},
			},
		},
		{
			col: colSchedules,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "scheduleId", Value: 1}}, Options: options.Index().SetName("scheduleId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "scheduledAt", Value: 1}}, Options: options.Index().SetName("status_scheduledAt")},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "scheduledAt", Value: -1}}, Options: options.Index().SetName("author_scheduledAt")},
			},
		},
		{
			col: colSourceReplacements,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "replacementId", Value: 1}}, Options: options.Index().SetName("replacementId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "videoUuid", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("video_created")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("status_created")},
			},
		},
		{
			col: colCoverExperiments,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "experimentId", Value: 1}}, Options: options.Index().SetName("experimentId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "workKind", Value: 1}, {Key: "workRef", Value: 1}}, Options: options.Index().SetName("author_work")},
			},
		},
		{
			col: colWatermarkTemplates,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}}, Options: options.Index().SetName("author_unique").SetUnique(true)},
			},
		},
		{
			col: colBlockedWords,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}}, Options: options.Index().SetName("author_unique").SetUnique(true)},
			},
		},
		{
			col: colInteractionItems,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "itemId", Value: 1}}, Options: options.Index().SetName("itemId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "deleted", Value: 1}, {Key: "kind", Value: 1}, {Key: "unread", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("author_inbox")},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "workRef", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("author_work_created")},
			},
		},
		{
			col: colDailyMetrics,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "date", Value: 1}}, Options: options.Index().SetName("author_date_unique").SetUnique(true)},
			},
		},
		{
			col: colWorkFunnels,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "workKind", Value: 1}, {Key: "workRef", Value: 1}}, Options: options.Index().SetName("author_work_unique").SetUnique(true)},
			},
		},
		{
			col: colAudienceProfiles,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "date", Value: 1}}, Options: options.Index().SetName("author_date_unique").SetUnique(true)},
			},
		},
		{
			col: colReportExports,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "exportId", Value: 1}}, Options: options.Index().SetName("exportId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("author_created")},
			},
		},
		{
			col: colCopyrightDeclarations,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "workKind", Value: 1}, {Key: "workRef", Value: 1}}, Options: options.Index().SetName("work_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("author_updated")},
			},
		},
		{
			col: colFingerprints,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "workKind", Value: 1}, {Key: "workRef", Value: 1}}, Options: options.Index().SetName("work_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("author_updated")},
			},
		},
		{
			col: colCollisionAlerts,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "alertId", Value: 1}}, Options: options.Index().SetName("alertId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "ownerAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("owner_created")},
			},
		},
		{
			col: colDMCAClaims,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "claimId", Value: 1}}, Options: options.Index().SetName("claimId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "claimantAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("claimant_created")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("status_created")},
			},
		},
	}

	for _, sp := range specs {
		if _, err := db.Collection(sp.col).Indexes().CreateMany(ctx, sp.models); err != nil {
			return err
		}
	}
	return nil
}
