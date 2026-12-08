// Package contributions builds passive analytics.collectors@1, dataexport.sources@1,
// and accounts.cleanup@1 hooks owned by domains.promotions without JSON-tagged structs.
package contributions

import (
	"context"
	"encoding/json"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

// NewAnalyticsCollector builds the passive analytics.collectors@1 contributor for ID "promotions".
func NewAnalyticsCollector(st api.Store) api.CollectorSpec {
	return api.CollectorSpec{
		Name: "promotions",
		Collect: func(ctx context.Context, dayKey string) (map[string]int64, error) {
			if st == nil {
				return map[string]int64{}, nil
			}
			return st.CollectAnalytics(ctx, dayKey)
		},
	}
}

// NewExportSource builds the dataexport.sources@1 contributor for ID "promotions".
func NewExportSource(st api.Store) content.ExportSource {
	return content.ExportSource{
		ID:       "promotions",
		Filename: "promotions-export.json",
		Export: func(ctx context.Context, accountID string) ([]byte, error) {
			if st == nil {
				return []byte(`{"briefs":[],"brandDeals":[],"campaigns":[],"negativeFeedback":[]}`), nil
			}
			bundle, err := st.ExportAccountData(ctx, accountID)
			if err != nil {
				return nil, err
			}
			return marshalExportBundle(bundle)
		},
	}
}

// NewCleanupHook builds the accounts.cleanup@1 contributor for ID "promotions".
func NewCleanupHook(st api.Store) content.CleanupHook {
	return content.CleanupHook{
		ID: "promotions",
		AnonymizeAccount: func(ctx context.Context, accountID string) error {
			if st == nil {
				return nil
			}
			return st.CleanupAccountData(ctx, accountID)
		},
	}
}

func marshalExportBundle(b api.ExportBundle) ([]byte, error) {
	briefs := make([]map[string]any, 0, len(b.Briefs))
	for _, br := range b.Briefs {
		briefs = append(briefs, map[string]any{
			"briefId":                 br.BriefID,
			"brandName":               br.BrandName,
			"title":                   br.Title,
			"budgetMinCents":          br.BudgetMinCents,
			"budgetMaxCents":          br.BudgetMaxCents,
			"currency":                br.Currency,
			"targetKinds":             br.TargetKinds,
			"targetPartitions":        br.TargetPartitions,
			"disclosureLabel":         br.DisclosureLabel,
			"status":                  br.Status,
			"deadlineAt":              br.DeadlineAt,
			"createdAt":               br.CreatedAt,
			"updatedAt":               br.UpdatedAt,
		})
	}
	deals := make([]map[string]any, 0, len(b.BrandDeals))
	for _, d := range b.BrandDeals {
		deals = append(deals, map[string]any{
			"dealId":              d.DealID,
			"briefId":             d.BriefID,
			"brandName":           d.BrandName,
			"creatorUid":          d.CreatorUID,
			"quotedCents":         d.QuotedCents,
			"currency":            d.Currency,
			"status":              d.Status,
			"deliverableWorkKind": d.DeliverableWorkKind,
			"deliverableWorkId":   d.DeliverableWorkID,
			"disclosureLocked":    d.DisclosureLocked,
			"submittedAt":         d.SubmittedAt,
			"settledAt":           d.SettledAt,
			"createdAt":           d.CreatedAt,
		})
	}
	campaigns := make([]map[string]any, 0, len(b.Campaigns))
	for _, c := range b.Campaigns {
		campaigns = append(campaigns, map[string]any{
			"campaignId":    c.CampaignID,
			"title":         c.Title,
			"creativeId":    c.CreativeID,
			"billingModel":  c.BillingModel,
			"bidCents":      c.BidCents,
			"budgetCents":   c.BudgetCents,
			"spentCents":    c.SpentCents,
			"currency":      c.Currency,
			"status":        c.Status,
			"impressions":   c.Impressions,
			"clicks":        c.Clicks,
			"createdAt":     c.CreatedAt,
		})
	}
	feedback := make([]map[string]any, 0, len(b.NegativeFeedback))
	for _, fb := range b.NegativeFeedback {
		feedback = append(feedback, map[string]any{
			"feedbackId":  fb.FeedbackID,
			"scope":       fb.Scope,
			"targetValue": fb.TargetValue,
			"reason":      fb.Reason,
			"createdAt":   fb.CreatedAt,
		})
	}
	return json.MarshalIndent(map[string]any{
		"briefs":           briefs,
		"brandDeals":       deals,
		"campaigns":        campaigns,
		"negativeFeedback": feedback,
	}, "", "  ")
}
