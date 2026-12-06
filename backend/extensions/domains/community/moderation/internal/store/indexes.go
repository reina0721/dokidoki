package store

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	colSensitiveWords         = "moderation-sensitive-words"
	colCases                  = "moderation-cases"
	colReports                = "moderation-reports"
	colActions                = "moderation-actions"
	colQASamples              = "moderation-qa-samples"
	colCapabilityRestrictions = "user-capability-restrictions"
	colCreditScores           = "user-credit-scores"
	colCreditScoreLedger      = "credit-score-ledger"
	colPenaltyNotices         = "penalty-notices"
	colAppeals                = "moderation-appeals"
	colJuryMembers            = "jury-members"
	colJuryCases              = "jury-cases"
	colJuryVotes              = "jury-votes"
	colCommunityNotes         = "community-notes"
	colCommunityNoteRatings   = "community-note-ratings"
)

// EnsureIndexes installs unique and read-path indexes across all 15 moderation collections.
func EnsureIndexes(ctx context.Context, db *mongo.Database) error {
	if db == nil {
		return nil
	}
	specs := []struct {
		col    string
		models []mongo.IndexModel
	}{
		{
			col: colSensitiveWords,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "wordId", Value: 1}}, Options: options.Index().SetName("wordId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "wordKey", Value: 1}}, Options: options.Index().SetName("wordKey_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "enabled", Value: 1}, {Key: "tier", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("enabled_tier_updated")},
			},
		},
		{
			col: colCases,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "caseId", Value: 1}}, Options: options.Index().SetName("caseId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "targetType", Value: 1}, {Key: "targetId", Value: 1}, {Key: "status", Value: 1}}, Options: options.Index().SetName("target_status")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "priorityScore", Value: -1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("status_priority_updated")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "resolvedAt", Value: -1}}, Options: options.Index().SetName("status_resolved")},
			},
		},
		{
			col: colReports,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "reportId", Value: 1}}, Options: options.Index().SetName("reportId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "caseId", Value: 1}, {Key: "reporterAccountId", Value: 1}}, Options: options.Index().SetName("case_reporter_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "reporterAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("reporter_created")},
				{Keys: bson.D{{Key: "createdAt", Value: -1}}, Options: options.Index().SetName("createdAt_desc")},
			},
		},
		{
			col: colActions,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "actionId", Value: 1}}, Options: options.Index().SetName("actionId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "caseId", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("case_created")},
				{Keys: bson.D{{Key: "subjectAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("subject_created")},
			},
		},
		{
			col: colQASamples,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "sampleId", Value: 1}}, Options: options.Index().SetName("sampleId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "caseId", Value: 1}}, Options: options.Index().SetName("caseId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "originalReviewer", Value: 1}, {Key: "status", Value: 1}, {Key: "drawnAt", Value: -1}}, Options: options.Index().SetName("reviewer_status_drawn")},
			},
		},
		{
			col: colCapabilityRestrictions,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "restrictionId", Value: 1}}, Options: options.Index().SetName("restrictionId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "capability", Value: 1}}, Options: options.Index().SetName("account_capability_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "issuedAt", Value: -1}}, Options: options.Index().SetName("issuedAt_desc")},
			},
		},
		{
			col: colCreditScores,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "accountId", Value: 1}}, Options: options.Index().SetName("accountId_unique").SetUnique(true)},
			},
		},
		{
			col: colCreditScoreLedger,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "ledgerId", Value: 1}}, Options: options.Index().SetName("ledgerId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("account_created")},
			},
		},
		{
			col: colPenaltyNotices,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "penaltyId", Value: 1}}, Options: options.Index().SetName("penaltyId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("account_created")},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "status", Value: 1}}, Options: options.Index().SetName("account_status")},
			},
		},
		{
			col: colAppeals,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "appealId", Value: 1}}, Options: options.Index().SetName("appealId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "penaltyId", Value: 1}}, Options: options.Index().SetName("penaltyId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("account_created")},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("status_created")},
				{Keys: bson.D{{Key: "reviewedAt", Value: -1}}, Options: options.Index().SetName("reviewedAt_desc")},
			},
		},
		{
			col: colJuryMembers,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "accountId", Value: 1}}, Options: options.Index().SetName("accountId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("status_updated")},
			},
		},
		{
			col: colJuryCases,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "juryCaseId", Value: 1}}, Options: options.Index().SetName("juryCaseId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "status", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("status_created")},
				{Keys: bson.D{{Key: "settledAt", Value: -1}}, Options: options.Index().SetName("settledAt_desc")},
			},
		},
		{
			col: colJuryVotes,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "voteId", Value: 1}}, Options: options.Index().SetName("voteId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "juryCaseId", Value: 1}, {Key: "jurorAccountId", Value: 1}}, Options: options.Index().SetName("juryCase_juror_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "jurorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("juror_created")},
			},
		},
		{
			col: colCommunityNotes,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "noteId", Value: 1}}, Options: options.Index().SetName("noteId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "targetType", Value: 1}, {Key: "targetRef", Value: 1}, {Key: "status", Value: 1}, {Key: "updatedAt", Value: -1}}, Options: options.Index().SetName("target_status_updated")},
				{Keys: bson.D{{Key: "authorAccountId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("author_created")},
				{Keys: bson.D{{Key: "publishedAt", Value: -1}}, Options: options.Index().SetName("publishedAt_desc")},
			},
		},
		{
			col: colCommunityNoteRatings,
			models: []mongo.IndexModel{
				{Keys: bson.D{{Key: "ratingId", Value: 1}}, Options: options.Index().SetName("ratingId_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "noteId", Value: 1}, {Key: "raterAccountId", Value: 1}}, Options: options.Index().SetName("note_rater_unique").SetUnique(true)},
				{Keys: bson.D{{Key: "noteId", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("note_created")},
				{Keys: bson.D{{Key: "createdAt", Value: -1}}, Options: options.Index().SetName("createdAt_desc")},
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
