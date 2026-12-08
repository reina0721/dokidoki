package httpapi

import (
	"slices"

	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/promotions/api"
)

// ProfilePreviewData carries optional hydrated public identity fields from profiles.cards@1.
type ProfilePreviewData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username,omitempty"`
	Nickname string `json:"nickname,omitempty"`
	Avatar   string `json:"avatar,omitempty"`
}

// --- Brand Briefs & Brand Deals DTOs ---

type CreateBriefRequest struct {
	BrandName               string   `json:"brandName"`
	Title                   string   `json:"title"`
	Description             string   `json:"description"`
	BudgetMinCents          int64    `json:"budgetMinCents"`
	BudgetMaxCents          int64    `json:"budgetMaxCents"`
	Currency                string   `json:"currency,omitempty"`
	TargetKinds             []string `json:"targetKinds,omitempty"`
	TargetPartitions        []string `json:"targetPartitions,omitempty"`
	DeliverableRequirements string   `json:"deliverableRequirements,omitempty"`
	DisclosureLabel         string   `json:"disclosureLabel,omitempty"`
	DeadlineAt              int64    `json:"deadlineAt,omitempty"`
}

type UpdateBriefRequest struct {
	BrandName               *string   `json:"brandName,omitempty"`
	Title                   *string   `json:"title,omitempty"`
	Description             *string   `json:"description,omitempty"`
	BudgetMinCents          *int64    `json:"budgetMinCents,omitempty"`
	BudgetMaxCents          *int64    `json:"budgetMaxCents,omitempty"`
	TargetKinds             *[]string `json:"targetKinds,omitempty"`
	TargetPartitions        *[]string `json:"targetPartitions,omitempty"`
	DeliverableRequirements *string   `json:"deliverableRequirements,omitempty"`
	DisclosureLabel         *string   `json:"disclosureLabel,omitempty"`
	Status                  *string   `json:"status,omitempty"`
	DeadlineAt              *int64    `json:"deadlineAt,omitempty"`
}

type BrandBriefData struct {
	BriefID                 string              `json:"briefId"`
	BrandAccountID          string              `json:"brandAccountId"`
	BrandUID                int64               `json:"brandUid"`
	BrandName               string              `json:"brandName"`
	BrandProfile            *ProfilePreviewData `json:"brandProfile,omitempty"`
	Title                   string              `json:"title"`
	Description             string              `json:"description"`
	BudgetMinCents          int64               `json:"budgetMinCents"`
	BudgetMaxCents          int64               `json:"budgetMaxCents"`
	Currency                string              `json:"currency"`
	TargetKinds             []string            `json:"targetKinds"`
	TargetPartitions        []string            `json:"targetPartitions"`
	DeliverableRequirements string              `json:"deliverableRequirements,omitempty"`
	DisclosureLabel         string              `json:"disclosureLabel"`
	Status                  string              `json:"status"`
	DeadlineAt              int64               `json:"deadlineAt,omitempty"`
	CreatedAt               int64               `json:"createdAt"`
	UpdatedAt               int64               `json:"updatedAt"`
}

type SubmitQuoteRequest struct {
	QuotedCents  int64  `json:"quotedCents"`
	ProposalNote string `json:"proposalNote,omitempty"`
}

type SubmitDeliverableRequest struct {
	WorkKind string `json:"workKind"`
	WorkID   string `json:"workId"`
}

type DisputeDealRequest struct {
	Reason string `json:"reason"`
}

type ResolveDealRequest struct {
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

type SettlementSummaryData struct {
	TxID              string `json:"txId,omitempty"`
	OrderID           string `json:"orderId,omitempty"`
	Status            string `json:"status,omitempty"`
	GrossCents        int64  `json:"grossCents"`
	PlatformFeeCents  int64  `json:"platformFeeCents"`
	NetCents          int64  `json:"netCents"`
	Currency          string `json:"currency,omitempty"`
	BuyerBalanceAfter int64  `json:"buyerBalanceAfter"`
	SplitApplied      bool   `json:"splitApplied"`
	Idempotent        bool   `json:"idempotent"`
}

type WorkDisclosureData struct {
	ContainsCommercialPromotion bool   `json:"containsCommercialPromotion"`
	DisclosureLabel             string `json:"disclosureLabel"`
	BrandDealID                 string `json:"brandDealId"`
	BrandName                   string `json:"brandName"`
	Locked                      bool   `json:"locked"`
}

type BrandDealData struct {
	DealID              string              `json:"dealId"`
	BriefID             string              `json:"briefId"`
	BrandAccountID      string              `json:"brandAccountId"`
	BrandName           string              `json:"brandName"`
	BrandProfile        *ProfilePreviewData `json:"brandProfile,omitempty"`
	CreatorAccountID    string              `json:"creatorAccountId"`
	CreatorUID          int64               `json:"creatorUid"`
	CreatorProfile      *ProfilePreviewData `json:"creatorProfile,omitempty"`
	QuotedCents         int64               `json:"quotedCents"`
	Currency            string              `json:"currency"`
	ProposalNote        string              `json:"proposalNote,omitempty"`
	Status              string              `json:"status"`
	EscrowID            string              `json:"escrowId,omitempty"`
	DeliverableWorkKind string              `json:"deliverableWorkKind,omitempty"`
	DeliverableWorkID   string              `json:"deliverableWorkId,omitempty"`
	DisclosureLabel     string              `json:"disclosureLabel"`
	DisclosureLocked    bool                `json:"disclosureLocked"`
	SubmittedAt         int64               `json:"submittedAt,omitempty"`
	AutoAcceptAt        int64               `json:"autoAcceptAt,omitempty"`
	SettledAt           int64               `json:"settledAt,omitempty"`
	DisputeReason       string              `json:"disputeReason,omitempty"`
	ResolutionNote      string              `json:"resolutionNote,omitempty"`
	CreatedAt           int64               `json:"createdAt"`
	UpdatedAt           int64               `json:"updatedAt"`
}

type DealSettlementData struct {
	Deal       BrandDealData          `json:"deal"`
	Settlement *SettlementSummaryData `json:"settlement,omitempty"`
	Idempotent bool                   `json:"idempotent"`
}

type SubmitDeliverableData struct {
	Deal       BrandDealData      `json:"deal"`
	WorkKey    string             `json:"workKey"`
	Disclosure WorkDisclosureData `json:"disclosure"`
}

// --- Self-Serve Native Feed Promotions DTOs ---

type CreativeUploadSessionRequest struct {
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes,omitempty"`
}

type CreativeUploadGrantData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt string            `json:"expiresAt"`
	Purpose   string            `json:"purpose"`
}

type CreateCampaignRequest struct {
	Title             string   `json:"title"`
	TargetKind        string   `json:"targetKind,omitempty"`
	TargetID          string   `json:"targetId,omitempty"`
	CreativeTitle     string   `json:"creativeTitle"`
	CreativeSummary   string   `json:"creativeSummary,omitempty"`
	CoverKey          string   `json:"coverKey,omitempty"`
	LandingURL        string   `json:"landingUrl,omitempty"`
	BillingModel      string   `json:"billingModel"`
	BidCents          int64    `json:"bidCents"`
	BudgetCents       int64    `json:"budgetCents"`
	Currency          string   `json:"currency,omitempty"`
	TargetPartitions  []string `json:"targetPartitions,omitempty"`
	TargetTags        []string `json:"targetTags,omitempty"`
	TargetKinds       []string `json:"targetKinds,omitempty"`
	DailyCapPerViewer int      `json:"dailyCapPerViewer,omitempty"`
	StartAt           int64    `json:"startAt,omitempty"`
	EndAt             int64    `json:"endAt,omitempty"`
}

type UpdateCampaignRequest struct {
	Title             *string   `json:"title,omitempty"`
	CreativeTitle     *string   `json:"creativeTitle,omitempty"`
	CreativeSummary   *string   `json:"creativeSummary,omitempty"`
	CoverKey          *string   `json:"coverKey,omitempty"`
	LandingURL        *string   `json:"landingUrl,omitempty"`
	BidCents          *int64    `json:"bidCents,omitempty"`
	TargetPartitions  *[]string `json:"targetPartitions,omitempty"`
	TargetTags        *[]string `json:"targetTags,omitempty"`
	TargetKinds       *[]string `json:"targetKinds,omitempty"`
	DailyCapPerViewer *int      `json:"dailyCapPerViewer,omitempty"`
	StartAt           *int64    `json:"startAt,omitempty"`
	EndAt             *int64    `json:"endAt,omitempty"`
}

type RejectCampaignRequest struct {
	Reason string `json:"reason"`
}

type CampaignData struct {
	CampaignID          string              `json:"campaignId"`
	AdvertiserAccountID string              `json:"advertiserAccountId"`
	AdvertiserUID       int64               `json:"advertiserUid"`
	AdvertiserProfile   *ProfilePreviewData `json:"advertiserProfile,omitempty"`
	Title               string              `json:"title"`
	CreativeID          string              `json:"creativeId"`
	TargetKind          string              `json:"targetKind,omitempty"`
	TargetID            string              `json:"targetId,omitempty"`
	CreativeTitle       string              `json:"creativeTitle"`
	CreativeSummary     string              `json:"creativeSummary,omitempty"`
	CoverKey            string              `json:"coverKey,omitempty"`
	LandingURL          string              `json:"landingUrl,omitempty"`
	BillingModel        string              `json:"billingModel"`
	BidCents            int64               `json:"bidCents"`
	BudgetCents         int64               `json:"budgetCents"`
	SpentCents          int64               `json:"spentCents"`
	RemainingBudgetCent int64               `json:"remainingBudgetCents"`
	Currency            string              `json:"currency"`
	EscrowID            string              `json:"escrowId,omitempty"`
	TargetPartitions    []string            `json:"targetPartitions"`
	TargetTags          []string            `json:"targetTags"`
	TargetKinds         []string            `json:"targetKinds"`
	DailyCapPerViewer   int                 `json:"dailyCapPerViewer"`
	Status              string              `json:"status"`
	RejectionReason     string              `json:"rejectionReason,omitempty"`
	StartAt             int64               `json:"startAt"`
	EndAt               int64               `json:"endAt,omitempty"`
	Impressions         int64               `json:"impressions"`
	Clicks              int64               `json:"clicks"`
	CreatedAt           int64               `json:"createdAt"`
	UpdatedAt           int64               `json:"updatedAt"`
}

type CampaignRefundData struct {
	Campaign      CampaignData           `json:"campaign"`
	RefundedCents int64                  `json:"refundedCents"`
	Settlement    *SettlementSummaryData `json:"settlement,omitempty"`
}

type RecordEventRequest struct {
	ImpressionToken string `json:"impressionToken"`
	EventType       string `json:"eventType"`
}

type RecordEventData struct {
	EventID             string `json:"eventId"`
	CampaignID          string `json:"campaignId"`
	CreativeID          string `json:"creativeId"`
	EventType           string `json:"eventType"`
	Recorded            bool   `json:"recorded"`
	Deduplicated        bool   `json:"deduplicated"`
	ChargedCents        int64  `json:"chargedCents"`
	RemainingBudgetCent int64  `json:"remainingBudgetCents"`
	CampaignStatus      string `json:"campaignStatus"`
}

type CreateFeedbackRequest struct {
	Scope       string `json:"scope"`
	TargetValue string `json:"targetValue"`
	Reason      string `json:"reason,omitempty"`
}

type NegativeFeedbackData struct {
	FeedbackID  string `json:"feedbackId"`
	Scope       string `json:"scope"`
	TargetValue string `json:"targetValue"`
	Reason      string `json:"reason,omitempty"`
	CreatedAt   int64  `json:"createdAt"`
}

func toProfilePreview(card ProfileCard, ok bool) *ProfilePreviewData {
	if !ok {
		return nil
	}
	return &ProfilePreviewData{
		UID:      card.UID,
		Username: card.Username,
		Nickname: card.Nickname,
		Avatar:   card.Avatar,
	}
}

func toBrandBriefData(b api.BrandBrief, cards map[string]ProfileCard) BrandBriefData {
	kinds := slices.Clone(b.TargetKinds)
	if kinds == nil {
		kinds = []string{}
	}
	parts := slices.Clone(b.TargetPartitions)
	if parts == nil {
		parts = []string{}
	}
	card, ok := cards[b.BrandAccountID]
	return BrandBriefData{
		BriefID:                 b.BriefID,
		BrandAccountID:          b.BrandAccountID,
		BrandUID:                b.BrandUID,
		BrandName:               b.BrandName,
		BrandProfile:            toProfilePreview(card, ok),
		Title:                   b.Title,
		Description:             b.Description,
		BudgetMinCents:          b.BudgetMinCents,
		BudgetMaxCents:          b.BudgetMaxCents,
		Currency:                b.Currency,
		TargetKinds:             kinds,
		TargetPartitions:        parts,
		DeliverableRequirements: b.DeliverableRequirements,
		DisclosureLabel:         b.DisclosureLabel,
		Status:                  b.Status,
		DeadlineAt:              b.DeadlineAt,
		CreatedAt:               b.CreatedAt,
		UpdatedAt:               b.UpdatedAt,
	}
}

func toBrandDealData(d api.BrandDeal, cards map[string]ProfileCard) BrandDealData {
	bCard, bOK := cards[d.BrandAccountID]
	cCard, cOK := cards[d.CreatorAccountID]
	return BrandDealData{
		DealID:              d.DealID,
		BriefID:             d.BriefID,
		BrandAccountID:      d.BrandAccountID,
		BrandName:           d.BrandName,
		BrandProfile:        toProfilePreview(bCard, bOK),
		CreatorAccountID:    d.CreatorAccountID,
		CreatorUID:          d.CreatorUID,
		CreatorProfile:      toProfilePreview(cCard, cOK),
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

func toSettlementSummaryData(res api.SettlementResult) *SettlementSummaryData {
	if res.TxID == "" && res.Status == "" && res.GrossCents == 0 && res.NetCents == 0 && !res.Idempotent {
		return nil
	}
	return &SettlementSummaryData{
		TxID:              res.TxID,
		OrderID:           res.OrderID,
		Status:            res.Status,
		GrossCents:        res.GrossCents,
		PlatformFeeCents:  res.PlatformFeeCents,
		NetCents:          res.NetCents,
		Currency:          res.Currency,
		BuyerBalanceAfter: res.BuyerBalanceAfter,
		SplitApplied:      res.SplitApplied,
		Idempotent:        res.Idempotent,
	}
}

func toCampaignData(c api.Campaign, cards map[string]ProfileCard) CampaignData {
	parts := slices.Clone(c.TargetPartitions)
	if parts == nil {
		parts = []string{}
	}
	tags := slices.Clone(c.TargetTags)
	if tags == nil {
		tags = []string{}
	}
	kinds := slices.Clone(c.TargetKinds)
	if kinds == nil {
		kinds = []string{}
	}
	card, ok := cards[c.AdvertiserAccountID]
	return CampaignData{
		CampaignID:          c.CampaignID,
		AdvertiserAccountID: c.AdvertiserAccountID,
		AdvertiserUID:       c.AdvertiserUID,
		AdvertiserProfile:   toProfilePreview(card, ok),
		Title:               c.Title,
		CreativeID:          c.CreativeID,
		TargetKind:          c.TargetKind,
		TargetID:            c.TargetID,
		CreativeTitle:       c.CreativeTitle,
		CreativeSummary:     c.CreativeSummary,
		CoverKey:            c.CoverKey,
		LandingURL:          c.LandingURL,
		BillingModel:        c.BillingModel,
		BidCents:            c.BidCents,
		BudgetCents:         c.BudgetCents,
		SpentCents:          c.SpentCents,
		RemainingBudgetCent: max(c.BudgetCents-c.SpentCents, 0),
		Currency:            c.Currency,
		EscrowID:            c.EscrowID,
		TargetPartitions:    parts,
		TargetTags:          tags,
		TargetKinds:         kinds,
		DailyCapPerViewer:   c.DailyCapPerViewer,
		Status:              c.Status,
		RejectionReason:     c.RejectionReason,
		StartAt:             c.StartAt,
		EndAt:               c.EndAt,
		Impressions:         c.Impressions,
		Clicks:              c.Clicks,
		CreatedAt:           c.CreatedAt,
		UpdatedAt:           c.UpdatedAt,
	}
}

func toNegativeFeedbackData(fb api.NegativeFeedback) NegativeFeedbackData {
	return NegativeFeedbackData{
		FeedbackID:  fb.FeedbackID,
		Scope:       fb.Scope,
		TargetValue: fb.TargetValue,
		Reason:      fb.Reason,
		CreatedAt:   fb.CreatedAt,
	}
}
