package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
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
	colCoinEscrows    = "growth-coin-escrows"
	colFanclubs       = "growth-fanclubs"
	colFanclubMembers = "growth-fanclub-members"
	colAnnualReports  = "growth-annual-reports"
)

// Schema returns the datastore.schemas@1 specification for all fourteen growth collections.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "growth",
		Order:    59,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name: colAccounts,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "accountId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
					{
						Name: "uid_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("uid")},
					},
				},
			},
			{
				Name: colExpLedger,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "eventId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("eventId")},
						Unique: true,
					},
					{
						Name: "account_createdAt_eventId_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("eventId"),
						},
					},
					{
						Name: "account_action_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("action"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colDailyExp,
				Indexes: []datastore.IndexSpec{
					{
						Name: "account_day_action_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("dayKey"),
							datastore.AscKey("action"),
						},
						Unique: true,
					},
				},
			},
			{
				Name: colQuizQuestions,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "questionId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("questionId")},
						Unique: true,
					},
					{
						Name: "category_active_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("category"),
							datastore.AscKey("active"),
						},
					},
				},
			},
			{
				Name: colQuizSessions,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "sessionId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("sessionId")},
						Unique: true,
					},
					{
						Name: "account_startedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("startedAt"),
						},
					},
					{
						Name: "account_passed_submittedAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("passed"),
							datastore.DescKey("submittedAt"),
						},
					},
				},
			},
			{
				Name: colCheckins,
				Indexes: []datastore.IndexSpec{
					{
						Name: "account_dayKey_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("dayKey"),
						},
						Unique: true,
					},
					{
						Name: "account_month_day_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("monthKey"),
							datastore.AscKey("dayKey"),
						},
					},
				},
			},
			{
				Name: colTaskDefs,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "taskId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("taskId")},
						Unique: true,
					},
					{
						Name: "kind_active_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("kind"),
							datastore.AscKey("active"),
						},
					},
				},
			},
			{
				Name: colTaskProgress,
				Indexes: []datastore.IndexSpec{
					{
						Name: "account_task_period_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("taskId"),
							datastore.AscKey("periodKey"),
						},
						Unique: true,
					},
					{
						Name: "account_period_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("periodKey"),
						},
					},
				},
			},
			{
				Name: colCoinAccounts,
				Columns: []datastore.ProjectedColumn{
					{Field: "accountId", Type: datastore.ColText},
					{Field: "balance", Type: datastore.ColInt64},
					{Field: "totalCredited", Type: datastore.ColInt64},
					{Field: "totalDebited", Type: datastore.ColInt64},
					{Field: "version", Type: datastore.ColInt64},
					{Field: "updatedAt", Type: datastore.ColInt64},
				},
				Indexes: []datastore.IndexSpec{
					{
						Name:   "coin_accountId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId")},
						Unique: true,
					},
				},
			},
			{
				Name: colCoinJournal,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "entryId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("entryId")},
						Unique: true,
					},
					{
						Name:          "idempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("idempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("idempotencyKey", ""),
					},
					{
						Name: "account_createdAt_entryId_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.DescKey("createdAt"),
							datastore.DescKey("entryId"),
						},
					},
					{
						Name: "account_reason_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("reason"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colCoinEscrows,
				Indexes: []datastore.IndexSpec{
					{
						Name: "escrow_reconciliation",
						Keys: []datastore.IndexKey{datastore.AscKey("reason"), datastore.AscKey("refKind"), datastore.AscKey("escrowId"), datastore.AscKey("createdAt")},
					},
					{
						Name:   "escrowId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("escrowId")},
						Unique: true,
					},
					{
						Name:          "holdIdempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("holdIdempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("holdIdempotencyKey", ""),
					},
					{
						Name:          "settleIdempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("settleIdempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("settleIdempotencyKey", ""),
					},
					{
						Name: "payer_status_createdAt_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("payerAccountId"),
							datastore.AscKey("status"),
							datastore.DescKey("createdAt"),
						},
					},
				},
			},
			{
				Name: colFanclubs,
				Indexes: []datastore.IndexSpec{
					{
						Name:   "creatorAccountId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("creatorAccountId")},
						Unique: true,
					},
					{
						Name: "creatorUid_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("creatorUid")},
					},
				},
			},
			{
				Name: colFanclubMembers,
				Indexes: []datastore.IndexSpec{
					{
						Name: "creator_member_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("creatorAccountId"),
							datastore.AscKey("memberAccountId"),
						},
						Unique: true,
					},
					{
						Name: "member_equipped_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("memberAccountId"),
							datastore.AscKey("equipped"),
						},
					},
					{
						Name: "member_intimacy_desc",
						Keys: []datastore.IndexKey{
							datastore.AscKey("memberAccountId"),
							datastore.DescKey("intimacy"),
						},
					},
				},
			},
			{
				Name: colAnnualReports,
				Indexes: []datastore.IndexSpec{
					{
						Name: "account_year_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("accountId"),
							datastore.AscKey("year"),
						},
						Unique: true,
					},
				},
			},
		},
	}
}
