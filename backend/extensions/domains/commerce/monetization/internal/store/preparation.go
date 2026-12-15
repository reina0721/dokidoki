package store

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
)

const (
	colWallets             = "commerce-wallets"
	colPaymentOrders       = "commerce-payment-orders"
	colEscrows             = "commerce-escrows"
	colLedgerEntries       = "commerce-ledger-entries"
	colCharges             = "monetization-charges"
	colThankYouAgg         = "monetization-thankyou-agg"
	colSponsorshipTiers    = "monetization-sponsorship-tiers"
	colSponsorships        = "monetization-sponsorships"
	colWorkTelemetry       = "monetization-work-telemetry"
	colIncentiveRuns       = "monetization-incentive-runs"
	colIncentiveStatements = "monetization-incentive-statements"
	colSplitAgreements     = "monetization-split-agreements"
	colSplitLedger         = "monetization-split-ledger"
)

// Schema returns the engine-agnostic datastore.schemas@1 specification for domains.monetization.
func Schema() datastore.SchemaSpec {
	return datastore.SchemaSpec{
		ID:       "monetization",
		Order:    61,
		Suborder: 0,
		Collections: []datastore.CollectionSpec{
			{
				Name:       colWallets,
				PrimaryKey: "_id",
				Columns: []datastore.ProjectedColumn{
					{Field: "accountId", Type: datastore.ColText},
					{Field: "currency", Type: datastore.ColText},
					{Field: "balanceCents", Type: datastore.ColInt64},
					{Field: "frozenCents", Type: datastore.ColInt64},
					{Field: "earningsAvailableCents", Type: datastore.ColInt64},
					{Field: "version", Type: datastore.ColInt64},
					{Field: "updatedAt", Type: datastore.ColInt64},
				},
				Indexes: []datastore.IndexSpec{
					{
						Name:   "account_currency_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("accountId"), datastore.AscKey("currency")},
						Unique: true,
					},
				},
			},
			{
				Name:       colPaymentOrders,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "orderId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("orderId")},
						Unique: true,
					},
					{
						Name:          "buyer_idempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("buyerAccountId"), datastore.AscKey("idempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("idempotencyKey", ""),
					},
					{
						Name:          "callbackEventId_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("callbackEventId")},
						Unique:        true,
						PartialFilter: datastore.Gt("callbackEventId", ""),
					},
					{
						Name:          "refundEventId_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("refundEventId")},
						Unique:        true,
						PartialFilter: datastore.Gt("refundEventId", ""),
					},
					{
						Name: "buyer_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("buyerAccountId"), datastore.DescKey("createdAt")},
					},
					{
						Name: "status_settledAt_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("settledAt")},
					},
				},
			},
			{
				Name:       colEscrows,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "escrowId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("escrowId")},
						Unique: true,
					},
					{
						Name:          "payer_freezeIdempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("payerAccountId"), datastore.AscKey("freezeIdempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("freezeIdempotencyKey", ""),
					},
					{
						Name: "payer_status_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("payerAccountId"), datastore.AscKey("status"), datastore.DescKey("createdAt")},
					},
				},
			},
			{
				Name:       colLedgerEntries,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "entryId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("entryId")},
						Unique: true,
					},
					{
						Name: "txId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("txId")},
					},
					{
						Name: "debit_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("debitAccount"), datastore.DescKey("createdAt"), datastore.DescKey("entryId")},
					},
					{
						Name: "credit_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("creditAccount"), datastore.DescKey("createdAt"), datastore.DescKey("entryId")},
					},
					{
						Name: "orderId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("orderId")},
					},
					{
						Name: "category_createdAt_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("category"), datastore.AscKey("createdAt")},
					},
				},
			},
			{
				Name:       colCharges,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "charge_orderId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("orderId")},
						Unique: true,
					},
					{
						Name:          "charge_buyer_idempotencyKey_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("buyerAccountId"), datastore.AscKey("idempotencyKey")},
						Unique:        true,
						PartialFilter: datastore.Gt("idempotencyKey", ""),
					},
					{
						Name: "charge_buyer_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("buyerAccountId"), datastore.DescKey("createdAt")},
					},
					{
						Name: "charge_recipient_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("recipientAccountId"), datastore.DescKey("createdAt")},
					},
				},
			},
			{
				Name:       colThankYouAgg,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name: "thankyou_scope_target_period_supporter_unique",
						Keys: []datastore.IndexKey{
							datastore.AscKey("scope"),
							datastore.AscKey("targetKey"),
							datastore.AscKey("periodKey"),
							datastore.AscKey("supporterKey"),
						},
						Unique: true,
					},
					{
						Name: "thankyou_leaderboard_rank_idx",
						Keys: []datastore.IndexKey{
							datastore.AscKey("scope"),
							datastore.AscKey("targetKey"),
							datastore.AscKey("periodKey"),
							datastore.DescKey("totalCents"),
							datastore.DescKey("lastChargedAt"),
						},
					},
				},
			},
			{
				Name:       colSponsorshipTiers,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "tierId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("tierId")},
						Unique: true,
					},
					{
						Name:   "creator_rank_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.AscKey("rank")},
						Unique: true,
					},
					{
						Name: "creator_active_rank_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.AscKey("active"), datastore.AscKey("rank")},
					},
				},
			},
			{
				Name:       colSponsorships,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "sponsorshipId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("sponsorshipId")},
						Unique: true,
					},
					{
						Name:   "subscriber_creator_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("subscriberAccountId"), datastore.AscKey("creatorAccountId")},
						Unique: true,
					},
					{
						Name: "creator_status_updatedAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.AscKey("status"), datastore.DescKey("updatedAt")},
					},
					{
						Name: "status_periodEnd_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("currentPeriodEnd")},
					},
					{
						Name: "status_graceEndsAt_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("status"), datastore.AscKey("graceEndsAt")},
					},
				},
			},
			{
				Name:       colWorkTelemetry,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "telemetry_period_work_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("periodKey"), datastore.AscKey("workKind"), datastore.AscKey("workId")},
						Unique: true,
					},
					{
						Name: "telemetry_period_creator_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("periodKey"), datastore.AscKey("creatorAccountId")},
					},
				},
			},
			{
				Name:       colIncentiveRuns,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "incentive_run_periodKey_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("periodKey")},
						Unique: true,
					},
					{
						Name: "incentive_run_startedAt_desc",
						Keys: []datastore.IndexKey{datastore.DescKey("startedAt")},
					},
				},
			},
			{
				Name:       colIncentiveStatements,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "incentive_statement_period_creator_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("periodKey"), datastore.AscKey("creatorAccountId")},
						Unique: true,
					},
					{
						Name: "incentive_statement_creator_period_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("creatorAccountId"), datastore.DescKey("periodKey")},
					},
				},
			},
			{
				Name:       colSplitAgreements,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "split_agreementId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("agreementId")},
						Unique: true,
					},
					{
						Name:          "split_work_active_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workId")},
						Unique:        true,
						PartialFilter: datastore.Eq("status", "active"),
					},
					{
						Name:          "split_work_pending_unique",
						Keys:          []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workId")},
						Unique:        true,
						PartialFilter: datastore.Eq("status", "pending_acceptance"),
					},
					{
						Name: "split_participant_updatedAt_desc",
						Keys: []datastore.IndexKey{datastore.MultikeyKey("participantAccountIds"), datastore.DescKey("updatedAt")},
					},
				},
			},
			{
				Name:       colSplitLedger,
				PrimaryKey: "_id",
				Indexes: []datastore.IndexSpec{
					{
						Name:   "splitEntryId_unique",
						Keys:   []datastore.IndexKey{datastore.AscKey("splitEntryId")},
						Unique: true,
					},
					{
						Name: "split_recipient_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("recipientAccountId"), datastore.DescKey("createdAt"), datastore.DescKey("splitEntryId")},
					},
					{
						Name: "split_work_createdAt_desc",
						Keys: []datastore.IndexKey{datastore.AscKey("workKind"), datastore.AscKey("workId"), datastore.DescKey("createdAt")},
					},
					{
						Name: "split_txId_idx",
						Keys: []datastore.IndexKey{datastore.AscKey("txId")},
					},
				},
			},
		},
	}
}
