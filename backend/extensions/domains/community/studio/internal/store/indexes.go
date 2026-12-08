package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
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

func collections() []datastore.CollectionSpec {
	return []datastore.CollectionSpec{
		{
			Name:       colDrafts,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "draftId_unique", Keys: []datastore.IndexKey{datastore.AscKey("draftId")}, Unique: true},
				{Name: "author_kind_updated", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("kind"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name:       colDraftVersions,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "draft_version_unique", Keys: []datastore.IndexKey{datastore.AscKey("draftId"), datastore.DescKey("versionNumber")}, Unique: true},
				{Name: "author_created", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colSchedules,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "scheduleId_unique", Keys: []datastore.IndexKey{datastore.AscKey("scheduleId")}, Unique: true},
				{Name: "status_scheduledAt", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("scheduledAt")}},
				{Name: "author_scheduledAt", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("scheduledAt")}},
			},
		},
		{
			Name:       colSourceReplacements,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "replacementId_unique", Keys: []datastore.IndexKey{datastore.AscKey("replacementId")}, Unique: true},
				{Name: "video_created", Keys: []datastore.IndexKey{datastore.AscKey("videoUuid"), datastore.DescKey("createdAt")}},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("createdAt")}},
			},
		},
		{
			Name:       colCoverExperiments,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "experimentId_unique", Keys: []datastore.IndexKey{datastore.AscKey("experimentId")}, Unique: true},
				{Name: "author_work", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("workKind"), datastore.AscKey("workRef")}},
			},
		},
		{
			Name:       colWatermarkTemplates,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "author_unique", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId")}, Unique: true},
			},
		},
		{
			Name:       colBlockedWords,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "author_unique", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId")}, Unique: true},
			},
		},
		{
			Name:       colInteractionItems,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "itemId_unique", Keys: []datastore.IndexKey{datastore.AscKey("itemId")}, Unique: true},
				{Name: "author_inbox", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("deleted"), datastore.AscKey("kind"), datastore.AscKey("unread"), datastore.DescKey("createdAt")}},
				{Name: "author_work_created", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("workRef"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colDailyMetrics,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "author_date_unique", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("date")}, Unique: true},
			},
		},
		{
			Name:       colWorkFunnels,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "author_work_unique", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("workKind"), datastore.AscKey("workRef")}, Unique: true},
			},
		},
		{
			Name:       colAudienceProfiles,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "author_date_unique", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.AscKey("date")}, Unique: true},
			},
		},
		{
			Name:       colReportExports,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "exportId_unique", Keys: []datastore.IndexKey{datastore.AscKey("exportId")}, Unique: true},
				{Name: "author_created", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colCopyrightDeclarations,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "work_unique", Keys: []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workRef")}, Unique: true},
				{Name: "author_updated", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name:       colFingerprints,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "work_unique", Keys: []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workRef")}, Unique: true},
				{Name: "author_updated", Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId"), datastore.DescKey("updatedAt")}},
			},
		},
		{
			Name:       colCollisionAlerts,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "alertId_unique", Keys: []datastore.IndexKey{datastore.AscKey("alertId")}, Unique: true},
				{Name: "owner_created", Keys: []datastore.IndexKey{datastore.AscKey("ownerAccountId"), datastore.DescKey("createdAt")}},
			},
		},
		{
			Name:       colDMCAClaims,
			PrimaryKey: "_id",
			Indexes: []datastore.IndexSpec{
				{Name: "claimId_unique", Keys: []datastore.IndexKey{datastore.AscKey("claimId")}, Unique: true},
				{Name: "claimant_created", Keys: []datastore.IndexKey{datastore.AscKey("claimantAccountId"), datastore.DescKey("createdAt")}},
				{Name: "status_created", Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("createdAt")}},
			},
		},
	}
}
