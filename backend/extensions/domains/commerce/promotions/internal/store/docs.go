package store

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

type brandBriefDoc struct {
	BriefID                 string   `store:"briefId"`
	BrandAccountID          string   `store:"brandAccountId"`
	BrandUID                int64    `store:"brandUid"`
	BrandName               string   `store:"brandName"`
	Title                   string   `store:"title"`
	Description             string   `store:"description"`
	BudgetMinCents          int64    `store:"budgetMinCents"`
	BudgetMaxCents          int64    `store:"budgetMaxCents"`
	Currency                string   `store:"currency"`
	TargetKinds             []string `store:"targetKinds,omitempty"`
	TargetPartitions        []string `store:"targetPartitions,omitempty"`
	DeliverableRequirements string   `store:"deliverableRequirements,omitempty"`
	DisclosureLabel         string   `store:"disclosureLabel,omitempty"`
	Status                  string   `store:"status"`
	DeadlineAt              int64    `store:"deadlineAt,omitempty"`
	CreatedAt               int64    `store:"createdAt"`
	UpdatedAt               int64    `store:"updatedAt"`
}

func (d brandBriefDoc) toAPI() api.BrandBrief {
	return api.BrandBrief{
		BriefID:                 d.BriefID,
		BrandAccountID:          d.BrandAccountID,
		BrandUID:                d.BrandUID,
		BrandName:               d.BrandName,
		Title:                   d.Title,
		Description:             d.Description,
		BudgetMinCents:          d.BudgetMinCents,
		BudgetMaxCents:          d.BudgetMaxCents,
		Currency:                d.Currency,
		TargetKinds:             slices.Clone(d.TargetKinds),
		TargetPartitions:        slices.Clone(d.TargetPartitions),
		DeliverableRequirements: d.DeliverableRequirements,
		DisclosureLabel:         d.DisclosureLabel,
		Status:                  d.Status,
		DeadlineAt:              d.DeadlineAt,
		CreatedAt:               d.CreatedAt,
		UpdatedAt:               d.UpdatedAt,
	}
}

type brandDealDoc struct {
	DealID              string `store:"dealId"`
	BriefID             string `store:"briefId"`
	BrandAccountID      string `store:"brandAccountId"`
	BrandName           string `store:"brandName"`
	CreatorAccountID    string `store:"creatorAccountId"`
	CreatorUID          int64  `store:"creatorUid"`
	QuotedCents         int64  `store:"quotedCents"`
	Currency            string `store:"currency"`
	ProposalNote        string `store:"proposalNote,omitempty"`
	Status              string `store:"status"`
	EscrowID            string `store:"escrowId,omitempty"`
	DeliverableWorkKind string `store:"deliverableWorkKind,omitempty"`
	DeliverableWorkID   string `store:"deliverableWorkId,omitempty"`
	DisclosureLabel     string `store:"disclosureLabel,omitempty"`
	DisclosureLocked    bool   `store:"disclosureLocked"`
	SubmittedAt         int64  `store:"submittedAt,omitempty"`
	AutoAcceptAt        int64  `store:"autoAcceptAt,omitempty"`
	SettledAt           int64  `store:"settledAt,omitempty"`
	DisputeReason       string `store:"disputeReason,omitempty"`
	ResolutionNote      string `store:"resolutionNote,omitempty"`
	CreatedAt           int64  `store:"createdAt"`
	UpdatedAt           int64  `store:"updatedAt"`
}

func (d brandDealDoc) toAPI() api.BrandDeal {
	return api.BrandDeal{
		DealID:              d.DealID,
		BriefID:             d.BriefID,
		BrandAccountID:      d.BrandAccountID,
		BrandName:           d.BrandName,
		CreatorAccountID:    d.CreatorAccountID,
		CreatorUID:          d.CreatorUID,
		QuotedCents:         d.QuotedCents,
		Currency:            d.Currency,
		ProposalNote:        d.ProposalNote,
		Status:              d.Status,
		EscrowID:            d.EscrowID,
		DeliverableWorkKind: d.DeliverableWorkKind,
		DeliverableWorkID:   d.DeliverableWorkID,
		DisclosureLabel:     d.DisclosureLabel,
		DisclosureLocked:    d.DisclosureLocked,
		SubmittedAt:         d.SubmittedAt,
		AutoAcceptAt:        d.AutoAcceptAt,
		SettledAt:           d.SettledAt,
		DisputeReason:       d.DisputeReason,
		ResolutionNote:      d.ResolutionNote,
		CreatedAt:           d.CreatedAt,
		UpdatedAt:           d.UpdatedAt,
	}
}

type workDisclosureDoc struct {
	WorkKey         string `store:"workKey"`
	BrandDealID     string `store:"brandDealId"`
	BrandName       string `store:"brandName"`
	DisclosureLabel string `store:"disclosureLabel"`
	Locked          bool   `store:"locked"`
	CreatedAt       int64  `store:"createdAt"`
}

func (d workDisclosureDoc) toAPI(fallbackLabel string) api.WorkDisclosure {
	label := d.DisclosureLabel
	if label == "" {
		label = fallbackLabel
	}
	return api.WorkDisclosure{
		ContainsCommercialPromotion: true,
		DisclosureLabel:             label,
		BrandDealID:                 d.BrandDealID,
		BrandName:                   d.BrandName,
		Locked:                      d.Locked,
	}
}

type campaignDoc struct {
	CampaignID          string   `store:"campaignId"`
	AdvertiserAccountID string   `store:"advertiserAccountId"`
	AdvertiserUID       int64    `store:"advertiserUid"`
	Title               string   `store:"title"`
	CreativeID          string   `store:"creativeId"`
	TargetKind          string   `store:"targetKind,omitempty"`
	TargetID            string   `store:"targetId,omitempty"`
	CreativeTitle       string   `store:"creativeTitle"`
	CreativeSummary     string   `store:"creativeSummary,omitempty"`
	CoverKey            string   `store:"coverKey,omitempty"`
	LandingURL          string   `store:"landingUrl,omitempty"`
	BillingModel        string   `store:"billingModel"`
	BidCents            int64    `store:"bidCents"`
	BudgetCents         int64    `store:"budgetCents"`
	SpentCents          int64    `store:"spentCents"`
	Currency            string   `store:"currency"`
	EscrowID            string   `store:"escrowId,omitempty"`
	EscrowRefunded      bool     `store:"escrowRefunded,omitempty"`
	TargetPartitions    []string `store:"targetPartitions,omitempty"`
	TargetTags          []string `store:"targetTags,omitempty"`
	TargetKinds         []string `store:"targetKinds,omitempty"`
	DailyCapPerViewer   int      `store:"dailyCapPerViewer"`
	Status              string   `store:"status"`
	RejectionReason     string   `store:"rejectionReason,omitempty"`
	StartAt             int64    `store:"startAt"`
	EndAt               int64    `store:"endAt,omitempty"`
	Impressions         int64    `store:"impressions"`
	Clicks              int64    `store:"clicks"`
	CreatedAt           int64    `store:"createdAt"`
	UpdatedAt           int64    `store:"updatedAt"`
}

func (d campaignDoc) toAPI() api.Campaign {
	return api.Campaign{
		CampaignID:          d.CampaignID,
		AdvertiserAccountID: d.AdvertiserAccountID,
		AdvertiserUID:       d.AdvertiserUID,
		Title:               d.Title,
		CreativeID:          d.CreativeID,
		TargetKind:          d.TargetKind,
		TargetID:            d.TargetID,
		CreativeTitle:       d.CreativeTitle,
		CreativeSummary:     d.CreativeSummary,
		CoverKey:            d.CoverKey,
		LandingURL:          d.LandingURL,
		BillingModel:        d.BillingModel,
		BidCents:            d.BidCents,
		BudgetCents:         d.BudgetCents,
		SpentCents:          d.SpentCents,
		Currency:            d.Currency,
		EscrowID:            d.EscrowID,
		TargetPartitions:    slices.Clone(d.TargetPartitions),
		TargetTags:          slices.Clone(d.TargetTags),
		TargetKinds:         slices.Clone(d.TargetKinds),
		DailyCapPerViewer:   d.DailyCapPerViewer,
		Status:              d.Status,
		RejectionReason:     d.RejectionReason,
		StartAt:             d.StartAt,
		EndAt:               d.EndAt,
		Impressions:         d.Impressions,
		Clicks:              d.Clicks,
		CreatedAt:           d.CreatedAt,
		UpdatedAt:           d.UpdatedAt,
	}
}

type viewerFreqDoc struct {
	ViewerAccountID string `store:"viewerAccountId"`
	DayKey          string `store:"dayKey"`
	CampaignID      string `store:"campaignId"`
	Count           int    `store:"count"`
	CreatedAt       int64  `store:"createdAt"`
	UpdatedAt       int64  `store:"updatedAt"`
}

type negativeFeedbackDoc struct {
	FeedbackID      string `store:"feedbackId"`
	ViewerAccountID string `store:"viewerAccountId"`
	Scope           string `store:"scope"`
	TargetValue     string `store:"targetValue"`
	Reason          string `store:"reason,omitempty"`
	CreatedAt       int64  `store:"createdAt"`
}

func (d negativeFeedbackDoc) toAPI() api.NegativeFeedback {
	return api.NegativeFeedback{
		FeedbackID:      d.FeedbackID,
		ViewerAccountID: d.ViewerAccountID,
		Scope:           d.Scope,
		TargetValue:     d.TargetValue,
		Reason:          d.Reason,
		CreatedAt:       d.CreatedAt,
	}
}

type promotionEventDoc struct {
	EventID         string `store:"eventId"`
	TokenID         string `store:"tokenId"`
	CampaignID      string `store:"campaignId"`
	CreativeID      string `store:"creativeId"`
	ViewerAccountID string `store:"viewerAccountId,omitempty"`
	EventType       string `store:"eventType"`
	ChargedCents    int64  `store:"chargedCents"`
	DayKey          string `store:"dayKey"`
	CreatedAt       int64  `store:"createdAt"`
}
