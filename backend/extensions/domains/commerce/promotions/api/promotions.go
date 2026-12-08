// Package api defines public domain models, sentinel errors, validation helpers,
// and narrow cross-leaf ports owned by domains.promotions.
package api

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
)

const (
	// Asset upload purpose for self-serve native promotion creative covers.
	PurposePromoCreative = "promo-creative"

	// Brand brief lifecycle states.
	BriefStatusOpen     = "open"
	BriefStatusClosed   = "closed"
	BriefStatusArchived = "archived"

	// Brand deal escrow and settlement states.
	DealStatusQuoted          = "quoted"
	DealStatusContracted      = "contracted"
	DealStatusEscrowFunded    = "escrow_funded"
	DealStatusSubmitted       = "submitted"
	DealStatusAcceptedSettled = "accepted_settled"
	DealStatusDisputed        = "disputed"
	DealStatusCanceled        = "canceled"
	DealStatusRefunded        = "refunded"

	// Administrative dispute resolution actions.
	ResolveActionRelease = "release"
	ResolveActionRefund  = "refund"

	// Native promotion campaign states.
	CampaignStatusPendingReview = "pending_review"
	CampaignStatusActive        = "active"
	CampaignStatusPaused        = "paused"
	CampaignStatusExhausted     = "exhausted"
	CampaignStatusRejected      = "rejected"
	CampaignStatusCompleted     = "completed"

	// Native promotion billing models.
	BillingModelCPM = "cpm"
	BillingModelCPC = "cpc"

	// Native promotion tracking event types.
	EventTypeImpression = "impression"
	EventTypeClick      = "click"

	// Viewer negative feedback scopes.
	FeedbackScopeCreative   = "creative"
	FeedbackScopeCampaign   = "campaign"
	FeedbackScopeAdvertiser = "advertiser"
	FeedbackScopeCategory   = "category"

	// Transparent feed injection badges.
	BadgeSponsored = "sponsored"
	BadgePromoted  = "promoted"

	// Supported feed injection surfaces.
	SurfaceForYou        = "for_you"
	SurfaceFollowingFeed = "following_feed"

	// Deliverable and promoted work kinds.
	WorkKindVideo      = "video"
	WorkKindMoment     = "moment"
	WorkKindArticle    = "article"
	WorkKindVisualWork = "visual_work"

	// Heavy worker identifiers (hyphenated to stay disjoint from locale keys).
	JobKindAutoAccept    = "promotions.auto-accept"
	ScheduleIDAutoAccept = "promotions.auto-accept-schedule"

	DefaultCurrency = "CNY"
)

var (
	ErrStorageUnavailable    = errors.New("promotions: storage backend unavailable")
	ErrSettlementUnavailable = errors.New("promotions: settlement service unavailable")
	ErrDisabled              = errors.New("promotions: disabled by runtime config")
	ErrNativeAdsDisabled     = errors.New("promotions: native promotions disabled by runtime config")
	ErrInvalidInput          = errors.New("promotions: invalid input")
	ErrInvalidCurrency       = errors.New("promotions: invalid currency")
	ErrInvalidBudget         = errors.New("promotions: invalid budget")
	ErrInvalidBid            = errors.New("promotions: invalid bid")
	ErrInvalidSchedule       = errors.New("promotions: invalid schedule window")
	ErrInvalidLandingURL     = errors.New("promotions: invalid landing url")
	ErrInvalidWorkRef        = errors.New("promotions: invalid deliverable work reference")
	ErrBriefNotFound         = errors.New("promotions: brand brief not found")
	ErrBriefNotOpen          = errors.New("promotions: brand brief is not open")
	ErrSelfQuoteNotAllowed   = errors.New("promotions: brand cannot quote own brief")
	ErrDealNotFound          = errors.New("promotions: brand deal not found")
	ErrDealForbidden         = errors.New("promotions: caller is not authorized for this brand deal")
	ErrInvalidDealState      = errors.New("promotions: brand deal state does not permit action")
	ErrWorkAlreadyDisclosed  = errors.New("promotions: deliverable work is already bound to a brand deal")
	ErrInsufficientBalance   = errors.New("promotions: insufficient wallet balance")
	ErrCampaignNotFound      = errors.New("promotions: campaign not found")
	ErrCampaignForbidden     = errors.New("promotions: caller does not own campaign")
	ErrInvalidCampaignState  = errors.New("promotions: campaign state does not permit action")
	ErrInvalidFeedbackScope  = errors.New("promotions: invalid negative feedback scope")
	ErrFeedbackNotFound      = errors.New("promotions: negative feedback rule not found")
	ErrInvalidEventType      = errors.New("promotions: invalid promotion event type")
	ErrInvalidImpressionTok  = errors.New("promotions: invalid impression token")
	ErrExpiredImpressionTok  = errors.New("promotions: expired impression token")
	ErrBudgetExhausted       = errors.New("promotions: campaign budget exhausted")
)

// --- Exported Cross-Leaf Ports (unnamed struct aliases for zero-import static binding) ---

// PromotionRequest carries feed context for selecting transparent native promoted slots.
type PromotionRequest = struct {
	Surface         string // "for_you" | "following_feed"
	ViewerAccountID string
	Partition       string
	Kind            string
	YouthOnly       bool
	ViewerIsVIP     bool
	PageLimit       int
	PageOffset      int
	OrganicKeys     []string
	BlockedAuthors  []string
	BlockedTags     []string
	BlockedTopics   []string
	ExcludedKeys    []string
}

// PromotedSlot is one native promoted card injected at InsertIndex in a feed response.
type PromotedSlot = struct {
	InsertIndex     int
	CampaignID      string
	CreativeID      string
	AdvertiserUID   int64
	TargetKind      string
	TargetID        string
	Title           string
	Summary         string
	CoverURL        string
	LandingURL      string
	Badge           string // "sponsored" | "promoted"
	DisclosureText  string
	ImpressionToken string
}

// FeedPromotionInjector is provided as "promotions.feed-injector@1.0.0" for feed & discovery leaves.
type FeedPromotionInjector interface {
	SelectSlots(ctx context.Context, req PromotionRequest) ([]PromotedSlot, error)
}

// WorkDisclosure carries mandatory commercial sponsorship disclosure state for one work.
type WorkDisclosure = struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// DisclosureReader is provided as "promotions.disclosures@1.0.0" for content leaves.
type DisclosureReader interface {
	BatchWorkDisclosures(ctx context.Context, keys []string) (map[string]WorkDisclosure, error) // key = "<kind>:<id>"
}

// --- Upstream Narrow Port Aliases ---

// SettlementLeg matches commerce.settlement@1.0.0.
type SettlementLeg = struct {
	RecipientAccountID string
	Role               string
	AmountCents        int64
}

// ChargeBuyerInput matches commerce.settlement@1.0.0.
type ChargeBuyerInput = struct {
	OrderID            string
	BuyerAccountID     string
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	Category           string
	AmountCents        int64
	Currency           string
	CommissionBps      int
	ExtraSplit         []SettlementLeg
	IdempotencyKey     string
	Now                int64
}

// SettlementResult matches commerce.settlement@1.0.0.
type SettlementResult = struct {
	TxID              string
	OrderID           string
	Status            string
	GrossCents        int64
	PlatformFeeCents  int64
	NetCents          int64
	Currency          string
	BuyerBalanceAfter int64
	SplitApplied      bool
	Idempotent        bool
}

// EscrowFreezeInput matches commerce.settlement@1.0.0.
type EscrowFreezeInput = struct {
	EscrowID       string
	PayerAccountID string
	Category       string
	RefID          string
	AmountCents    int64
	Currency       string
	IdempotencyKey string
	Now            int64
}

// EscrowReleaseInput matches commerce.settlement@1.0.0.
type EscrowReleaseInput = struct {
	EscrowID           string
	RecipientAccountID string
	WorkKind           string
	WorkID             string
	CommissionBps      int
	AmountCents        int64
	IdempotencyKey     string
	Now                int64
}

// EscrowRefundInput matches commerce.settlement@1.0.0.
type EscrowRefundInput = struct {
	EscrowID       string
	AmountCents    int64
	IdempotencyKey string
	Now            int64
}

// SettlementPort structurally matches commerce.settlement@1.0.0.
type SettlementPort interface {
	ChargeBuyer(ctx context.Context, in ChargeBuyerInput) (SettlementResult, error)
	FreezeEscrow(ctx context.Context, in EscrowFreezeInput) (SettlementResult, error)
	ReleaseEscrow(ctx context.Context, in EscrowReleaseInput) (SettlementResult, error)
	RefundEscrow(ctx context.Context, in EscrowRefundInput) (SettlementResult, error)
	GetWalletBalance(ctx context.Context, accountID, currency string) (int64, error)
}

// CollectorSpec structurally matches analytics.collectors@1.
type CollectorSpec = struct {
	Name    string
	Collect func(ctx context.Context, dayKey string) (map[string]int64, error)
}

// --- Domain Models (no JSON tags on domain entities) ---

type BrandBrief struct {
	BriefID                 string
	BrandAccountID          string
	BrandUID                int64
	BrandName               string
	Title                   string
	Description             string
	BudgetMinCents          int64
	BudgetMaxCents          int64
	Currency                string
	TargetKinds             []string
	TargetPartitions        []string
	DeliverableRequirements string
	DisclosureLabel         string
	Status                  string
	DeadlineAt              int64
	CreatedAt               int64
	UpdatedAt               int64
}

type CreateBriefInput struct {
	BrandAccountID          string
	BrandUID                int64
	BrandName               string
	Title                   string
	Description             string
	BudgetMinCents          int64
	BudgetMaxCents          int64
	Currency                string
	TargetKinds             []string
	TargetPartitions        []string
	DeliverableRequirements string
	DisclosureLabel         string
	DeadlineAt              int64
	Now                     int64
}

type UpdateBriefInput struct {
	BriefID                 string
	BrandAccountID          string
	BrandName               *string
	Title                   *string
	Description             *string
	BudgetMinCents          *int64
	BudgetMaxCents          *int64
	TargetKinds             *[]string
	TargetPartitions        *[]string
	DeliverableRequirements *string
	DisclosureLabel         *string
	Status                  *string
	DeadlineAt              *int64
	Now                     int64
}

type ListBriefsQuery struct {
	Status         string
	Partition      string
	Kind           string
	BrandAccountID string
	Page           int
	PageSize       int
}

type BrandBriefPage struct {
	Items []BrandBrief
	Total int64
}

type BrandDeal struct {
	DealID              string
	BriefID             string
	BrandAccountID      string
	BrandName           string
	CreatorAccountID    string
	CreatorUID          int64
	QuotedCents         int64
	Currency            string
	ProposalNote        string
	Status              string
	EscrowID            string
	DeliverableWorkKind string
	DeliverableWorkID   string
	DisclosureLabel     string
	DisclosureLocked    bool
	SubmittedAt         int64
	AutoAcceptAt        int64
	SettledAt           int64
	DisputeReason       string
	ResolutionNote      string
	CreatedAt           int64
	UpdatedAt           int64
}

type SubmitQuoteInput struct {
	BriefID          string
	CreatorAccountID string
	CreatorUID       int64
	QuotedCents      int64
	ProposalNote     string
	Now              int64
}

type ListDealsQuery struct {
	AccountID string
	Role      string // "all" | "brand" | "creator"
	BriefID   string
	Status    string
	Page      int
	PageSize  int
}

type BrandDealPage struct {
	Items []BrandDeal
	Total int64
}

type DealSettlementOutcome struct {
	Deal       BrandDeal
	Settlement SettlementResult
	Idempotent bool
}

type SubmitDeliverableInput struct {
	DealID           string
	CreatorAccountID string
	WorkKind         string
	WorkID           string
	Now              int64
}

type SubmitDeliverableOutcome struct {
	Deal       BrandDeal
	WorkKey    string
	Disclosure WorkDisclosure
}

type ResolveDealInput struct {
	DealID         string
	AdminAccountID string
	Action         string // "release" | "refund"
	Note           string
	Now            int64
}

type AutoAcceptSummary struct {
	Scanned  int
	Accepted int
	Failed   int
}

type Campaign struct {
	CampaignID          string
	AdvertiserAccountID string
	AdvertiserUID       int64
	Title               string
	CreativeID          string
	TargetKind          string
	TargetID            string
	CreativeTitle       string
	CreativeSummary     string
	CoverKey            string
	LandingURL          string
	BillingModel        string
	BidCents            int64
	BudgetCents         int64
	SpentCents          int64
	Currency            string
	EscrowID            string
	TargetPartitions    []string
	TargetTags          []string
	TargetKinds         []string
	DailyCapPerViewer   int
	Status              string
	RejectionReason     string
	StartAt             int64
	EndAt               int64
	Impressions         int64
	Clicks              int64
	CreatedAt           int64
	UpdatedAt           int64
}

type CreateCampaignInput struct {
	AdvertiserAccountID string
	AdvertiserUID       int64
	Title               string
	TargetKind          string
	TargetID            string
	CreativeTitle       string
	CreativeSummary     string
	CoverKey            string
	LandingURL          string
	BillingModel        string
	BidCents            int64
	BudgetCents         int64
	Currency            string
	TargetPartitions    []string
	TargetTags          []string
	TargetKinds         []string
	DailyCapPerViewer   int
	StartAt             int64
	EndAt               int64
	Now                 int64
}

type UpdateCampaignInput struct {
	CampaignID          string
	AdvertiserAccountID string
	Title               *string
	CreativeTitle       *string
	CreativeSummary     *string
	CoverKey            *string
	LandingURL          *string
	BidCents            *int64
	TargetPartitions    *[]string
	TargetTags          *[]string
	TargetKinds         *[]string
	DailyCapPerViewer   *int
	StartAt             *int64
	EndAt               *int64
	Now                 int64
}

type ListCampaignsQuery struct {
	AdvertiserAccountID string
	AdvertiserUID       int64
	Status              string
	Page                int
	PageSize            int
}

type CampaignPage struct {
	Items []Campaign
	Total int64
}

type CampaignRefundOutcome struct {
	Campaign      Campaign
	RefundedCents int64
	Settlement    *SettlementResult
}

type RecordEventInput struct {
	ImpressionToken string
	EventType       string // "impression" | "click"
	ViewerAccountID string
	Now             int64
}

type RecordEventOutcome struct {
	EventID             string
	CampaignID          string
	CreativeID          string
	EventType           string
	Recorded            bool
	Deduplicated        bool
	ChargedCents        int64
	RemainingBudgetCent int64
	CampaignStatus      string
}

type NegativeFeedback struct {
	FeedbackID      string
	ViewerAccountID string
	Scope           string
	TargetValue     string
	Reason          string
	CreatedAt       int64
}

type CreateFeedbackInput struct {
	ViewerAccountID string
	Scope           string
	TargetValue     string
	Reason          string
	Now             int64
}

type ExportBundle struct {
	Briefs           []BrandBrief
	BrandDeals       []BrandDeal
	Campaigns        []Campaign
	NegativeFeedback []NegativeFeedback
}

// Store is the complete persistence and orchestration contract provided as "promotions.store@1.0.0".
type Store interface {
	FeedPromotionInjector
	DisclosureReader

	// Brand Briefs & Brand Deals
	CreateBrief(ctx context.Context, in CreateBriefInput) (BrandBrief, error)
	GetBrief(ctx context.Context, briefID string) (BrandBrief, error)
	ListBriefs(ctx context.Context, q ListBriefsQuery) (BrandBriefPage, error)
	UpdateBrief(ctx context.Context, in UpdateBriefInput) (BrandBrief, error)
	SubmitQuote(ctx context.Context, in SubmitQuoteInput) (BrandDeal, error)
	GetDeal(ctx context.Context, dealID string) (BrandDeal, error)
	ListDeals(ctx context.Context, q ListDealsQuery) (BrandDealPage, error)
	FundDeal(ctx context.Context, dealID, brandAccountID string, now int64) (DealSettlementOutcome, error)
	SubmitDeliverable(ctx context.Context, in SubmitDeliverableInput) (SubmitDeliverableOutcome, error)
	AcceptDeliverable(ctx context.Context, dealID, brandAccountID string, now int64) (DealSettlementOutcome, error)
	DisputeDeal(ctx context.Context, dealID, actorAccountID, reason string, now int64) (BrandDeal, error)
	CancelDeal(ctx context.Context, dealID, brandAccountID string, now int64) (DealSettlementOutcome, error)
	ResolveDisputedDeal(ctx context.Context, in ResolveDealInput) (DealSettlementOutcome, error)
	AutoAcceptOverdueDeals(ctx context.Context, now int64, limit int) (AutoAcceptSummary, error)

	// Self-Serve Native Feed Promotions
	CreateCampaign(ctx context.Context, in CreateCampaignInput) (Campaign, error)
	GetCampaign(ctx context.Context, campaignID string) (Campaign, error)
	ListCampaigns(ctx context.Context, q ListCampaignsQuery) (CampaignPage, error)
	UpdateCampaign(ctx context.Context, in UpdateCampaignInput) (Campaign, error)
	PauseCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (Campaign, error)
	ResumeCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (Campaign, error)
	CompleteCampaign(ctx context.Context, campaignID, advertiserAccountID string, now int64) (CampaignRefundOutcome, error)
	ApproveCampaign(ctx context.Context, campaignID, adminAccountID string, now int64) (Campaign, error)
	RejectCampaign(ctx context.Context, campaignID, adminAccountID, reason string, now int64) (CampaignRefundOutcome, error)
	RecordEvent(ctx context.Context, in RecordEventInput) (RecordEventOutcome, error)

	// Viewer Negative Feedback
	AddNegativeFeedback(ctx context.Context, in CreateFeedbackInput) (NegativeFeedback, error)
	ListNegativeFeedback(ctx context.Context, viewerAccountID string) ([]NegativeFeedback, error)
	DeleteNegativeFeedback(ctx context.Context, viewerAccountID, feedbackID string) error

	// Analytics, Data Export, Account Cleanup
	CollectAnalytics(ctx context.Context, dayKey string) (map[string]int64, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// --- Pure Domain Helpers ---

// FormatWorkKey normalizes (kind, id) into the canonical "<kind>:<id>" disclosure lookup key.
func FormatWorkKey(kind, id string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	v := strings.TrimSpace(id)
	if k == "" || v == "" {
		return ""
	}
	return k + ":" + v
}

// ValidWorkKind reports whether kind is a supported deliverable or promoted work type.
func ValidWorkKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case WorkKindVideo, WorkKindMoment, WorkKindArticle, WorkKindVisualWork:
		return true
	default:
		return false
	}
}

// ValidBriefStatus reports whether status is a valid brand brief lifecycle state.
func ValidBriefStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case BriefStatusOpen, BriefStatusClosed, BriefStatusArchived:
		return true
	default:
		return false
	}
}

// ValidBillingModel reports whether model is "cpm" or "cpc".
func ValidBillingModel(model string) bool {
	switch strings.ToLower(strings.TrimSpace(model)) {
	case BillingModelCPM, BillingModelCPC:
		return true
	default:
		return false
	}
}

// ValidEventType reports whether evType is "impression" or "click".
func ValidEventType(evType string) bool {
	switch strings.ToLower(strings.TrimSpace(evType)) {
	case EventTypeImpression, EventTypeClick:
		return true
	default:
		return false
	}
}

// ValidFeedbackScope reports whether scope is one of creative, campaign, advertiser, or category.
func ValidFeedbackScope(scope string) bool {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case FeedbackScopeCreative, FeedbackScopeCampaign, FeedbackScopeAdvertiser, FeedbackScopeCategory:
		return true
	default:
		return false
	}
}

// UnitCostCents computes the minimum integer-cent billing step for one billable event.
// For CPM, bidCents is per 1000 impressions and rounds up to at least 1 cent per billable impression.
// For CPC, bidCents is charged directly per billable click.
func UnitCostCents(billingModel string, bidCents int64) int64 {
	switch strings.ToLower(strings.TrimSpace(billingModel)) {
	case BillingModelCPC:
		if bidCents <= 0 {
			return 1
		}
		return bidCents
	case BillingModelCPM:
		if bidCents <= 0 {
			return 1
		}
		cost := (bidCents + 999) / 1000
		if cost < 1 {
			return 1
		}
		return cost
	default:
		return 0
	}
}

// EventCostCents returns the cent deduction for one (billingModel, eventType) pair.
func EventCostCents(billingModel, eventType string, bidCents int64) int64 {
	model := strings.ToLower(strings.TrimSpace(billingModel))
	ev := strings.ToLower(strings.TrimSpace(eventType))
	if model == BillingModelCPM && ev == EventTypeImpression {
		return UnitCostCents(BillingModelCPM, bidCents)
	}
	if model == BillingModelCPC && ev == EventTypeClick {
		return UnitCostCents(BillingModelCPC, bidCents)
	}
	return 0
}

// NormalizeSlugList trims, lowercases, deduplicates, and caps a slice of targeting slugs or tags.
func NormalizeSlugList(raw []string, maxItems int) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, min(len(raw), maxItems))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		v := strings.ToLower(strings.TrimSpace(item))
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
		if maxItems > 0 && len(out) >= maxItems {
			break
		}
	}
	slices.Sort(out)
	return out
}

// ValidateLandingURL ensures landingURL is empty or a safe http(s) URL or root-relative path.
func ValidateLandingURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > 1024 {
		return "", ErrInvalidLandingURL
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidLandingURL
		}
	}
	if strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
		return trimmed, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", ErrInvalidLandingURL
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "https" && scheme != "http") || parsed.Host == "" {
		return "", ErrInvalidLandingURL
	}
	return trimmed, nil
}
