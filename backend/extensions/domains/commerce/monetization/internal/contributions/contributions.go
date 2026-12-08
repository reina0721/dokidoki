// Package contributions builds passive analytics.collectors@1, dataexport.sources@1,
// and accounts.cleanup@1 hooks owned by domains.monetization without JSON-tagged business structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/monetization/api"
)

// AnalyticsCollectorSpec structurally matches analytics.collectors@1 without importing domains.analytics.
type AnalyticsCollectorSpec = struct {
	Name    string
	Collect func(ctx context.Context, dayKey string) (map[string]int64, error)
}

// NewAnalyticsCollector builds the analytics.collectors@1 contributor emitting daily monetization revenue metrics.
func NewAnalyticsCollector(st api.Store) AnalyticsCollectorSpec {
	return AnalyticsCollectorSpec{
		Name: "monetization",
		Collect: func(ctx context.Context, dayKey string) (map[string]int64, error) {
			if st == nil {
				return map[string]int64{
					"monetization.revenue.gross_cents": 0,
				}, nil
			}
			m, err := st.CollectDayRevenueMetrics(ctx, dayKey)
			if err != nil {
				return nil, err
			}
			return map[string]int64{
				"monetization.revenue.gross_cents":        m.GrossCents,
				"monetization.revenue.platform_fee_cents": m.PlatformFeeCents,
				"monetization.sponsorships.active":        m.ActiveSponsorships,
			}, nil
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor for ID "monetization".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "monetization",
		Filename: "monetization-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"wallets":[],"ledgerEntries":[],"charges":[],"sponsorshipTiers":[],"sponsorships":[],"incentiveStatements":[],"splitAgreements":[],"splitLedger":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "monetization".
func NewCleanupHook(st api.Store, clk clock.Source) content.CleanupHook {
	return content.CleanupHook{
		ID: "monetization",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID, clock.Now(clk).UnixMilli())
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	wallets := make([]map[string]any, 0, len(b.Wallets))
	for _, w := range b.Wallets {
		wallets = append(wallets, map[string]any{
			"accountId":              w.AccountID,
			"currency":               w.Currency,
			"balanceCents":           w.BalanceCents,
			"frozenCents":            w.FrozenCents,
			"earningsAvailableCents": w.EarningsAvailableCents,
			"totalCreditedCents":     w.TotalCreditedCents,
			"totalDebitedCents":      w.TotalDebitedCents,
			"version":                w.Version,
			"createdAt":              w.CreatedAt,
			"updatedAt":              w.UpdatedAt,
		})
	}

	ledgerRows := make([]map[string]any, 0, len(b.LedgerEntries))
	for _, e := range b.LedgerEntries {
		ledgerRows = append(ledgerRows, map[string]any{
			"entryId":       e.EntryID,
			"txId":          e.TxID,
			"debitAccount":  e.DebitAccount,
			"creditAccount": e.CreditAccount,
			"amountCents":   e.AmountCents,
			"currency":      e.Currency,
			"category":      e.Category,
			"orderId":       e.OrderID,
			"workKind":      e.WorkKind,
			"workId":        e.WorkID,
			"createdAt":     e.CreatedAt,
		})
	}

	chargeRows := make([]map[string]any, 0, len(b.Charges))
	for _, c := range b.Charges {
		chargeRows = append(chargeRows, map[string]any{
			"orderId":            c.OrderID,
			"buyerAccountId":     c.BuyerAccountID,
			"recipientAccountId": c.RecipientAccountID,
			"workKind":           c.WorkKind,
			"workId":             c.WorkID,
			"amountCents":        c.AmountCents,
			"platformFeeCents":   c.PlatformFeeCents,
			"netCents":           c.NetCents,
			"currency":           c.Currency,
			"payMode":            c.PayMode,
			"status":             c.Status,
			"anonymous":          c.Anonymous,
			"message":            c.Message,
			"createdAt":          c.CreatedAt,
			"settledAt":          c.SettledAt,
		})
	}

	tierRows := make([]map[string]any, 0, len(b.SponsorshipTiers))
	for _, t := range b.SponsorshipTiers {
		tierRows = append(tierRows, map[string]any{
			"tierId":                t.TierID,
			"name":                  t.Name,
			"description":           t.Description,
			"priceCents":            t.PriceCents,
			"currency":              t.Currency,
			"rank":                  t.Rank,
			"allowOriginalDownload": t.AllowOriginalDownload,
			"perks":                 t.Perks,
			"active":                t.Active,
			"createdAt":             t.CreatedAt,
		})
	}

	subRows := make([]map[string]any, 0, len(b.Sponsorships))
	for _, s := range b.Sponsorships {
		subRows = append(subRows, map[string]any{
			"sponsorshipId":         s.SponsorshipID,
			"subscriberAccountId":   s.SubscriberAccountID,
			"creatorAccountId":      s.CreatorAccountID,
			"tierId":                s.TierID,
			"tierName":              s.TierName,
			"tierRank":              s.TierRank,
			"priceCents":            s.PriceCents,
			"currency":              s.Currency,
			"status":                s.Status,
			"autoRenew":             s.AutoRenew,
			"currentPeriodStart":    s.CurrentPeriodStart,
			"currentPeriodEnd":      s.CurrentPeriodEnd,
			"graceEndsAt":           s.GraceEndsAt,
			"canceledAt":            s.CanceledAt,
			"renewalCount":          s.RenewalCount,
		})
	}

	stmtRows := make([]map[string]any, 0, len(b.IncentiveStatements))
	for _, st := range b.IncentiveStatements {
		lines := make([]map[string]any, 0, len(st.WorkBreakdown))
		for _, l := range st.WorkBreakdown {
			lines = append(lines, map[string]any{
				"workKind":          l.WorkKind,
				"workId":            l.WorkID,
				"rawScore":          l.RawScore,
				"fraudFactor":       l.FraudFactor,
				"adjustedScore":     l.AdjustedScore,
				"grossWorkCents":    l.GrossWorkCents,
				"creatorShareCents": l.CreatorShareCents,
				"splitApplied":      l.SplitApplied,
				"role":              l.Role,
			})
		}
		stmtRows = append(stmtRows, map[string]any{
			"statementId":        st.StatementID,
			"runId":              st.RunID,
			"periodKey":          st.PeriodKey,
			"currency":           st.Currency,
			"totalPayoutCents":   st.TotalPayoutCents,
			"totalAdjustedScore": st.TotalAdjustedScore,
			"workBreakdown":      lines,
			"settledAt":          st.SettledAt,
		})
	}

	agreeRows := make([]map[string]any, 0, len(b.SplitAgreements))
	for _, ag := range b.SplitAgreements {
		rules := make([]map[string]any, 0, len(ag.Rules))
		for _, r := range ag.Rules {
			rules = append(rules, map[string]any{
				"accountId":  r.AccountID,
				"role":       r.Role,
				"shareBps":   r.ShareBps,
				"accepted":   r.Accepted,
				"acceptedAt": r.AcceptedAt,
			})
		}
		agreeRows = append(agreeRows, map[string]any{
			"agreementId":       ag.AgreementID,
			"workKind":          ag.WorkKind,
			"workId":            ag.WorkID,
			"proposerAccountId": ag.ProposerAccountID,
			"status":            ag.Status,
			"rules":             rules,
			"createdAt":         ag.CreatedAt,
			"activatedAt":       ag.ActivatedAt,
		})
	}

	splitRows := make([]map[string]any, 0, len(b.SplitLedger))
	for _, sl := range b.SplitLedger {
		splitRows = append(splitRows, map[string]any{
			"splitEntryId":  sl.SplitEntryID,
			"txId":          sl.TxID,
			"orderId":       sl.OrderID,
			"agreementId":   sl.AgreementID,
			"workKind":      sl.WorkKind,
			"workId":        sl.WorkID,
			"category":      sl.Category,
			"role":          sl.Role,
			"shareBps":      sl.ShareBps,
			"grossNetCents": sl.GrossNetCents,
			"amountCents":   sl.AmountCents,
			"currency":      sl.Currency,
			"createdAt":     sl.CreatedAt,
		})
	}

	payload := map[string]any{
		"wallets":             wallets,
		"ledgerEntries":       ledgerRows,
		"charges":             chargeRows,
		"sponsorshipTiers":    tierRows,
		"sponsorships":        subRows,
		"incentiveStatements": stmtRows,
		"splitAgreements":     agreeRows,
		"splitLedger":         splitRows,
	}
	return json.MarshalIndent(payload, "", "  ")
}
