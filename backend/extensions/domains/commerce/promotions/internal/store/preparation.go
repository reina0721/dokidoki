package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colBrandBriefs      = "promotions-brand-briefs"
	colBrandDeals       = "promotions-brand-deals"
	colWorkDisclosures  = "promotions-work-disclosures"
	colCampaigns        = "promotions-campaigns"
	colViewerFreq       = "promotions-viewer-freq"
	colNegativeFeedback = "promotions-negative-feedback"
	colEvents           = "promotions-events"
)

// Schema returns the declarative datastore.schemas@1 specification for domains.promotions.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "promotions",
		Order:    61,
		Suborder: 2,
		Collections: []datastore.CollectionSpec{
			{
				Name: colBrandBriefs,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "briefId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("briefId")},
						Unique: true,
					},
					{
						Name: "status_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "brandAccountId_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("brandAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colBrandDeals,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "dealId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("dealId")},
						Unique: true,
					},
					{
						Name: "brief_creator_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("briefId"),
							datastore.AscKey("creatorAccountId"),
						},
					},
					{
						Name: "brand_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("brandAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "creator_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "status_autoAcceptAt_asc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("autoAcceptAt"),
						},
					},
				},
			},
			{
				Name: colWorkDisclosures,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "workKey_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("workKey")},
						Unique: true,
					},
					{
						Name: "brandDealId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("brandDealId")},
					},
				},
			},
			{
				Name: colCampaigns,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "campaignId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("campaignId")},
						Unique: true,
					},
					{
						Name: "status_schedule_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("startAt"),
							datastore.AscKey("endAt"),
						},
					},
					{
						Name: "advertiser_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("advertiserAccountId"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colViewerFreq,
				Indexes: []datastore.IndexSpec{
					{
						Name: "viewer_day_campaign_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("viewerAccountId"),
							datastore.AscKey("dayKey"),
							datastore.AscKey("campaignId"),
						},
						Unique: true,
					},
					{
						Name: "viewer_day_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("viewerAccountId"),
							datastore.AscKey("dayKey"),
						},
					},
				},
			},
			{
				Name: colNegativeFeedback,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "feedbackId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("feedbackId")},
						Unique: true,
					},
					{
						Name: "viewer_scope_target_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("viewerAccountId"),
							datastore.AscKey("scope"),
							datastore.AscKey("targetValue"),
						},
						Unique: true,
					},
				},
			},
			{
				Name: colEvents,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "eventId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("eventId")},
						Unique: true,
					},
					{
						Name: "campaign_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("campaignId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "dayKey_eventType_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("dayKey"),
							datastore.AscKey("eventType"),
						},
					},
				},
			},
		},
	}
}
