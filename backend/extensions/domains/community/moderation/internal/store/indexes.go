package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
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

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       colSensitiveWords,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "wordId_unique", Keys: []datastore.IndexKey{datastore.AscKey("wordId")}, Unique: true},
				{Name: "wordKey_unique", Keys: []datastore.IndexKey{datastore.AscKey("wordKey")}, Unique: true},
				{Name: "enabled_tier_updated", Keys: []datastore.IndexKey{datastore.AscKey("enabled"), datastore.AscKey("tier"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name:       colCases,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "caseId_unique", Keys: []datastore.IndexKey{datastore.AscKey("caseId")}, Unique: true},
				{Name: "target_status", Keys: []datastore.IndexKey{datastore.AscKey("targetType"), datastore.AscKey("targetId"), datastore.AscKey("status")}},
				{Name: "status_priority_updated", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.DescKey("priorityScore"), datastore.DescKey("updatedAt")}},
				{Name: "status_resolved", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.DescKey("resolvedAt")}},
			},
		},
		{
			Name:       colReports,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "reportId_unique", Keys: []datastore.IndexKey{datastore.AscKey("reportId")}, Unique: true},
				{Name: "case_reporter_unique", Keys: []datastore.IndexKey{datastore.AscKey("caseId"), datastore.AscKey("reporterAccountId")}, Unique: true},
				{Name: "reporter_created", Keys: []datastore.IndexKey{datastore.AscKey("reporterAccountId"), datastore.DescKey("createdAt")}},
				{Name: "createdAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colActions,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "actionId_unique", Keys: []datastore.IndexKey{datastore.AscKey("actionId")}, Unique: true},
				{Name: "case_created", Keys: []datastore.IndexKey{datastore.AscKey("caseId"), datastore.AscKey("createdAt")}},
				{Name: "subject_created", Keys: []datastore.IndexKey{datastore.AscKey("subjectAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colQASamples,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "sampleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("sampleId")}, Unique: true},
				{Name: "caseId_unique", Keys: []datastore.IndexKey{datastore.AscKey("caseId")}, Unique: true},
				{Name: "reviewer_status_drawn", Keys: []datastore.IndexKey{datastore.AscKey("originalReviewer"), datastore.AscKey("status"), datastore.DescKey("drawnAt")}},
			},
		},
		{
			Name:       colCapabilityRestrictions,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "restrictionId_unique", Keys: []datastore.IndexKey{datastore.AscKey("restrictionId")}, Unique: true},
				{Name: "account_capability_unique", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.AscKey("capability")}, Unique: true},
				{Name: "issuedAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("issuedAt")}},
			},
		},
		{
			Name:       colCreditScores,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "accountId_unique", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}, Unique: true},
			},
		},
		{
			Name:       colCreditScoreLedger,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "ledgerId_unique", Keys: []datastore.IndexKey{datastore.AscKey("ledgerId")}, Unique: true},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colPenaltyNotices,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "penaltyId_unique", Keys: []datastore.IndexKey{datastore.AscKey("penaltyId")}, Unique: true},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
				{Name: "account_status", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.AscKey("status")}},
			},
		},
		{
			Name:       colAppeals,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "appealId_unique", Keys: []datastore.IndexKey{datastore.AscKey("appealId")}, Unique: true},
				{Name: "penaltyId_unique", Keys: []datastore.IndexKey{datastore.AscKey("penaltyId")}, Unique: true},
				{Name: "account_created", Keys: []datastore.IndexKey{datastore.AscKey("accountId"), datastore.DescKey("createdAt")}},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("createdAt")}},
				{Name: "reviewedAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("reviewedAt")}},
			},
		},
		{
			Name:       colJuryMembers,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "accountId_unique", Keys: []datastore.IndexKey{datastore.AscKey("accountId")}, Unique: true},
				{Name: "status_updated", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name:       colJuryCases,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "juryCaseId_unique", Keys: []datastore.IndexKey{datastore.AscKey("juryCaseId")}, Unique: true},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("createdAt")}},
				{Name: "settledAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("settledAt")}},
			},
		},
		{
			Name:       colJuryVotes,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "voteId_unique", Keys: []datastore.IndexKey{datastore.AscKey("voteId")}, Unique: true},
				{Name: "juryCase_juror_unique", Keys: []datastore.IndexKey{datastore.AscKey("juryCaseId"), datastore.AscKey("jurorAccountId")}, Unique: true},
				{Name: "juror_created", Keys: []datastore.IndexKey{datastore.AscKey("jurorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colCommunityNotes,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "noteId_unique", Keys: []datastore.IndexKey{datastore.AscKey("noteId")}, Unique: true},
				{Name: "target_status_updated", Keys: []datastore.IndexKey{datastore.AscKey("targetType"), datastore.AscKey("targetRef"), datastore.AscKey("status"), datastore.DescKey("updatedAt")}},
				{Name: "author_created", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("createdAt")}},
				{Name: "publishedAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("publishedAt")}},
			},
		},
		{
			Name:       colCommunityNoteRatings,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "ratingId_unique", Keys: []datastore.IndexKey{datastore.AscKey("ratingId")}, Unique: true},
				{Name: "note_rater_unique", Keys: []datastore.IndexKey{datastore.AscKey("noteId"), datastore.AscKey("raterAccountId")}, Unique: true},
				{Name: "note_created", Keys: []datastore.IndexKey{datastore.AscKey("noteId"), datastore.AscKey("createdAt")}},
				{Name: "createdAt_desc", Keys: []datastore.IndexKey{datastore.DescKey("createdAt")}},
			},
		},
	}
}
