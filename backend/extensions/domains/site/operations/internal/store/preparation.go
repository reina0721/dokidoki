package store

import (
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colPlacements          = "site-placements"
	colContests            = "site-contests"
	colContestEntries      = "contest-entries"
	colContestRewardLedger = "contest-reward-ledger"
	colEditorialDocs       = "site-editorial-docs"
	colSupportTickets      = "support-tickets"
	colSupportTicketMsgs   = "support-ticket-messages"
	colStatusHealthSamples = "status-health-samples"
	colStatusIncidents     = "status-incidents"
	healthSampleTTL        = 30 * 24 * time.Hour // 30 days retention
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.operations.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "operations",
		Order:    166,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       colPlacements,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "placement_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "enabled_priority_updatedAt_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("enabled"),
							datastore.DescKey("priority"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "kind_partition_enabled_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.AscKey("partitionId"),
							datastore.AscKey("enabled"),
						},
					},
				},
			},
			{
				Name:       colContests,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "contest_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name:   "contest_slug_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("slug")},
						Unique: true,
					},
					{
						Name: "status_startAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("startAt"),
						},
					},
				},
			},
			{
				Name:       colContestEntries,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "contest_entry_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "contest_work_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("contestId"),
							datastore.AscKey("workType"),
							datastore.AscKey("workRef"),
						},
						Unique: true,
					},
					{
						Name: "contest_author_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("contestId"),
							datastore.AscKey("authorAccountId"),
						},
					},
					{
						Name: "contest_score_rank_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("contestId"),
							datastore.DescKey("finalScore"),
							datastore.AscKey("submittedAt"),
						},
					},
					{
						Name: "entry_authorAccountId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId")},
					},
				},
			},
			{
				Name:       colContestRewardLedger,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "reward_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "contest_entry_reward_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("contestId"),
							datastore.AscKey("entryId"),
						},
						Unique: true,
					},
					{
						Name: "contest_rank_asc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("contestId"),
							datastore.AscKey("rank"),
						},
					},
				},
			},
			{
				Name:       colEditorialDocs,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "editorial_doc_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "docType_slug_locale_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("docType"),
							datastore.AscKey("slug"),
							datastore.AscKey("locale"),
						},
						Unique:        true,
						PartialFilter: datastore.Gt("slug", ""),
					},
					{
						Name: "docType_published_pinned_publishedAt_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("docType"),
							datastore.AscKey("published"),
							datastore.DescKey("pinned"),
							datastore.DescKey("publishedAt"),
						},
					},
				},
			},
			{
				Name:       colSupportTickets,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "support_ticket_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "ticket_account_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
						},
					},
					{
						Name: "ticket_status_priority_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.AscKey("priority"),
							datastore.DescKey("updatedAt"),
						},
					},
					{
						Name: "ticket_assignee_updatedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("assignee"),
							datastore.DescKey("updatedAt"),
						},
					},
				},
			},
			{
				Name:       colSupportTicketMsgs,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "ticket_msg_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "ticket_msg_ticketId_createdAt_asc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("ticketId"),
							datastore.AscKey("createdAt"),
						},
					},
					{
						Name: "ticket_msg_authorAccountId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("authorAccountId")},
					},
				},
			},
			{
				Name:       colStatusHealthSamples,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "health_sample_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name:        "health_sample_ttl",
						Keys:        []datastore.IndexKey{datastore.AscKey("sampledAtTime")},
						ExpireAfter: healthSampleTTL,
					},
					{
						Name: "health_sample_component_sampledAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("component"),
							datastore.DescKey("sampledAt"),
						},
					},
					{
						Name: "health_sample_sampledAt_desc",
						Keys: []datastore.IndexKey{datastore.DescKey("sampledAt")},
					},
				},
			},
			{
				Name:       colStatusIncidents,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "incident_id_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("id")},
						Unique: true,
					},
					{
						Name: "incident_status_startedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("status"),
							datastore.DescKey("startedAt"),
						},
					},
				},
			},
		},
	}
}
