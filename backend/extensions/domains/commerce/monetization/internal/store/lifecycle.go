package store

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/internal/ledger"
)

// CollectDayRevenueMetrics aggregates settled monetization revenue (excluding admin top-ups)
// for a single UTC dayKey (YYYY-MM-DD) for analytics.collectors@1.
func (s *MonetizationStore) CollectDayRevenueMetrics(ctx context.Context, dayKey string) (api.DayRevenueMetrics, error) {
	startMs, endMs, ok := ledger.DayWindowMillis(strings.TrimSpace(dayKey))
	if !ok {
		return api.DayRevenueMetrics{}, api.ErrInvalidPeriodKey
	}
	orderCol, err := s.col(colPaymentOrders)
	if err != nil {
		return api.DayRevenueMetrics{}, err
	}
	var aggRows []struct {
		GrossCents       int64 `store:"grossCents"`
		PlatformFeeCents int64 `store:"platformFeeCents"`
	}
	if err := orderCol.AggregateGroup(ctx, datastore.GroupQuery{
		Match: datastore.And(
			datastore.Eq("status", api.OrderStatusSettled),
			datastore.Ne("payMode", api.PayModeAdminCredit),
			datastore.Gte("settledAt", startMs),
			datastore.Lt("settledAt", endMs),
		),
		Metrics: []datastore.GroupMetric{
			{As: "grossCents", Func: datastore.AggSum, Field: "grossCents"},
			{As: "platformFeeCents", Func: datastore.AggSum, Field: "platformFeeCents"},
		},
	}, &aggRows); err != nil {
		return api.DayRevenueMetrics{}, err
	}

	var out api.DayRevenueMetrics
	if len(aggRows) > 0 {
		out.GrossCents = aggRows[0].GrossCents
		out.PlatformFeeCents = aggRows[0].PlatformFeeCents
	}

	subCol, err := s.col(colSponsorships)
	if err != nil {
		return out, err
	}
	activeCount, err := subCol.Count(ctx, datastore.Eq("status", api.SponsorshipStatusActive))
	if err != nil {
		return out, err
	}
	out.ActiveSponsorships = activeCount
	return out, nil
}

// ExportAccountData aggregates an account's monetization records for GDPR / dataexport.sources@1.
func (s *MonetizationStore) ExportAccountData(ctx context.Context, accountID string) (api.ExportBundle, error) {
	acct := strings.TrimSpace(accountID)
	if acct == "" {
		return api.ExportBundle{}, api.ErrInvalidInput
	}
	bundle := api.ExportBundle{}

	if col, err := s.col(colWallets); err == nil {
		var docs []walletDoc
		if err := col.Find(ctx, datastore.Eq("accountId", acct), datastore.FindOptions{}, &docs); err == nil {
			for _, d := range docs {
				bundle.Wallets = append(bundle.Wallets, toWallet(d))
			}
		}
	}

	if col, err := s.col(colLedgerEntries); err == nil {
		var docs []ledgerEntryDoc
		if err := col.Find(
			ctx,
			datastore.Or(datastore.Eq("debitAccount", acct), datastore.Eq("creditAccount", acct)),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}, Limit: 5000},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.LedgerEntries = append(bundle.LedgerEntries, toLedgerEntry(d))
			}
		}
	}

	if col, err := s.col(colCharges); err == nil {
		var docs []chargeDoc
		if err := col.Find(
			ctx,
			datastore.Or(datastore.Eq("buyerAccountId", acct), datastore.Eq("recipientAccountId", acct)),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}, Limit: 2000},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.Charges = append(bundle.Charges, toCharge(d))
			}
		}
	}

	if col, err := s.col(colSponsorshipTiers); err == nil {
		var docs []sponsorshipTierDoc
		if err := col.Find(
			ctx,
			datastore.Eq("creatorAccountId", acct),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Asc("rank")}},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.SponsorshipTiers = append(bundle.SponsorshipTiers, toSponsorshipTier(d))
			}
		}
	}

	if col, err := s.col(colSponsorships); err == nil {
		var docs []sponsorshipDoc
		if err := col.Find(
			ctx,
			datastore.Or(datastore.Eq("subscriberAccountId", acct), datastore.Eq("creatorAccountId", acct)),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("updatedAt")}, Limit: 2000},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.Sponsorships = append(bundle.Sponsorships, toSponsorship(d))
			}
		}
	}

	if col, err := s.col(colIncentiveStatements); err == nil {
		var docs []incentiveStatementDoc
		if err := col.Find(
			ctx,
			datastore.Eq("creatorAccountId", acct),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("periodKey")}},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.IncentiveStatements = append(bundle.IncentiveStatements, toIncentiveStatement(d))
			}
		}
	}

	if col, err := s.col(colSplitAgreements); err == nil {
		var docs []splitAgreementDoc
		if err := col.Find(
			ctx,
			datastore.Eq("participantAccountIds", acct),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("updatedAt")}},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.SplitAgreements = append(bundle.SplitAgreements, toSplitAgreement(d))
			}
		}
	}

	if col, err := s.col(colSplitLedger); err == nil {
		var docs []splitLedgerDoc
		if err := col.Find(
			ctx,
			datastore.Eq("recipientAccountId", acct),
			datastore.FindOptions{Sort: []datastore.SortField{datastore.Desc("createdAt")}, Limit: 2000},
			&docs,
		); err == nil {
			for _, d := range docs {
				bundle.SplitLedger = append(bundle.SplitLedger, toSplitLedgerEntry(d))
			}
		}
	}

	return bundle, nil
}

// CleanupAccountData cancels active recurring sponsorships, deactivates creator tiers,
// and anonymizes supporter PII on thank-you leaderboards while preserving immutable
// financial double-entry ledger integrity.
func (s *MonetizationStore) CleanupAccountData(ctx context.Context, accountID string, now int64) error {
	acct := strings.TrimSpace(accountID)
	if acct == "" {
		return nil
	}
	ts := s.nowMilli(now)

	// Cancel outgoing recurring sponsorships and deactivate owned tiers.
	if col, err := s.col(colSponsorships); err == nil {
		if _, err := col.UpdateMany(
			ctx,
			datastore.And(
				datastore.Eq("subscriberAccountId", acct),
				datastore.In("status", []string{api.SponsorshipStatusActive, api.SponsorshipStatusGracePeriod}),
			),
			datastore.NewMutation().
				Set("status", api.SponsorshipStatusCanceled).
				Set("autoRenew", false).
				Set("canceledAt", ts).
				Set("updatedAt", ts),
		); err != nil {
			return err
		}
	}
	if col, err := s.col(colSponsorshipTiers); err == nil {
		if _, err := col.UpdateMany(
			ctx,
			datastore.And(datastore.Eq("creatorAccountId", acct), datastore.Eq("active", true)),
			datastore.NewMutation().Set("active", false).Set("updatedAt", ts),
		); err != nil {
			return err
		}
	}
	// Anonymize supporter display metadata on public thank-you leaderboards and charge messages.
	if col, err := s.col(colThankYouAgg); err == nil {
		if _, err := col.UpdateMany(
			ctx,
			datastore.Eq("supporterAccountId", acct),
			datastore.NewMutation().
				Set("anonymous", true).
				Set("supporterAccountId", "").
				Set("supporterUid", int64(0)).
				Set("lastMessage", "").
				Set("updatedAt", ts),
		); err != nil {
			return err
		}
	}
	if col, err := s.col(colCharges); err == nil {
		if _, err := col.UpdateMany(
			ctx,
			datastore.Eq("buyerAccountId", acct),
			datastore.NewMutation().
				Set("anonymous", true).
				Set("message", "").
				Set("updatedAt", ts),
		); err != nil {
			return err
		}
	}
	return nil
}
