package httpapi

import (
	"github.com/reina0721/dokidoki/backend/extensions/domains/commerce/storefront/api"
)

// --- Group 1: Platform VIP & Coupons DTOs ---

type CreateVIPPlanRequest struct {
	PlanID             string `json:"planId,omitempty"`
	Name               string `json:"name"`
	BillingMonths      int    `json:"billingMonths"`
	PriceCents         int64  `json:"priceCents"`
	Currency           string `json:"currency"`
	MonthlyCoins       int64  `json:"monthlyCoins"`
	MonthlyCouponCents int64  `json:"monthlyCouponCents"`
	Active             *bool  `json:"active,omitempty"`
}

type UpdateVIPPlanRequest struct {
	Name               *string `json:"name,omitempty"`
	BillingMonths      *int    `json:"billingMonths,omitempty"`
	PriceCents         *int64  `json:"priceCents,omitempty"`
	Currency           *string `json:"currency,omitempty"`
	MonthlyCoins       *int64  `json:"monthlyCoins,omitempty"`
	MonthlyCouponCents *int64  `json:"monthlyCouponCents,omitempty"`
	Active             *bool   `json:"active,omitempty"`
}

type VIPPlanData struct {
	PlanID             string `json:"planId"`
	Name               string `json:"name"`
	BillingMonths      int    `json:"billingMonths"`
	PriceCents         int64  `json:"priceCents"`
	Currency           string `json:"currency"`
	MonthlyCoins       int64  `json:"monthlyCoins"`
	MonthlyCouponCents int64  `json:"monthlyCouponCents"`
	Active             bool   `json:"active"`
	CreatedAt          int64  `json:"createdAt"`
	UpdatedAt          int64  `json:"updatedAt"`
}

type VIPSubscriptionData struct {
	AccountID          string `json:"accountId"`
	PlanID             string `json:"planId"`
	PlanName           string `json:"planName"`
	BillingMonths      int    `json:"billingMonths"`
	PriceCents         int64  `json:"priceCents"`
	Currency           string `json:"currency"`
	MonthlyCoins       int64  `json:"monthlyCoins"`
	MonthlyCouponCents int64  `json:"monthlyCouponCents"`
	Status             string `json:"status"`
	AutoRenew          bool   `json:"autoRenew"`
	CurrentPeriodStart int64  `json:"currentPeriodStart"`
	CurrentPeriodEnd   int64  `json:"currentPeriodEnd"`
	GraceEndsAt        int64  `json:"graceEndsAt"`
	LastBenefitMonth   string `json:"lastBenefitMonth"`
	CanceledAt         int64  `json:"canceledAt"`
	CreatedAt          int64  `json:"createdAt"`
	UpdatedAt          int64  `json:"updatedAt"`
}

type PlaybackPolicyData struct {
	IsVIP          bool `json:"isVip"`
	VIPMinHeight   int  `json:"vipMinHeight"`
	VIPMinFPS      int  `json:"vipMinFps"`
	VIPRequiresHDR bool `json:"vipRequiresHdr"`
	AllowHDR       bool `json:"allowHdr"`
	MaxHeight      int  `json:"maxHeight"`
	MaxFPS         int  `json:"maxFps"`
}

type MyVIPData struct {
	HasSubscription bool                 `json:"hasSubscription"`
	IsEffectiveVIP  bool                 `json:"isEffectiveVip"`
	Subscription    *VIPSubscriptionData `json:"subscription,omitempty"`
	PlaybackPolicy  PlaybackPolicyData   `json:"playbackPolicy"`
}

type SubscribeVIPRequest struct {
	PlanID         string `json:"planId"`
	AutoRenew      *bool  `json:"autoRenew,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

type SubscribeVIPData struct {
	Subscription VIPSubscriptionData `json:"subscription"`
	TxID         string              `json:"txId"`
	AmountCents  int64               `json:"amountCents"`
	Currency     string              `json:"currency"`
	Idempotent   bool                `json:"idempotent"`
}

type CancelVIPRequest struct {
	Immediate bool `json:"immediate,omitempty"`
}

type DiscountCouponData struct {
	CouponID    string `json:"couponId"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
	Source      string `json:"source"`
	MonthKey    string `json:"monthKey"`
	ExpiresAt   int64  `json:"expiresAt"`
	UsedAt      int64  `json:"usedAt"`
	UsedOrderID string `json:"usedOrderId"`
	CreatedAt   int64  `json:"createdAt"`
}

type DeleteOutcomeData struct {
	Deleted  bool `json:"deleted"`
	Archived bool `json:"archived"`
}

type AdminUserVIPData struct {
	User            CreatorSummaryData   `json:"user"`
	AccountID       string               `json:"accountId"`
	HasSubscription bool                 `json:"hasSubscription"`
	IsEffectiveVIP  bool                 `json:"isEffectiveVip"`
	Subscription    *VIPSubscriptionData `json:"subscription,omitempty"`
	PlaybackPolicy  PlaybackPolicyData   `json:"playbackPolicy"`
	Coupons         []DiscountCouponData `json:"coupons"`
}

type AdminGrantVIPRequest struct {
	Action string `json:"action,omitempty"`
	PlanID string `json:"planId,omitempty"`
	Days   int    `json:"days,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type AdminTakedownRequest struct {
	Reason string `json:"reason,omitempty"`
}

// --- Group 2: Paid Offerings & Course Progress DTOs ---

type CourseChapterRequest struct {
	ChapterID       string `json:"chapterId,omitempty"`
	Title           string `json:"title"`
	TargetKind      string `json:"targetKind"`
	TargetID        string `json:"targetId"`
	SortOrder       int    `json:"sortOrder,omitempty"`
	IsTrialPreview  bool   `json:"isTrialPreview"`
	DurationSeconds int    `json:"durationSeconds"`
}

type CourseChapterData struct {
	ChapterID       string `json:"chapterId"`
	Title           string `json:"title"`
	TargetKind      string `json:"targetKind"`
	TargetID        string `json:"targetId"`
	SortOrder       int    `json:"sortOrder"`
	IsTrialPreview  bool   `json:"isTrialPreview"`
	DurationSeconds int    `json:"durationSeconds"`
	Locked          bool   `json:"locked"`
}

type CreatePaidOfferingRequest struct {
	Kind          string                 `json:"kind"`
	Title         string                 `json:"title"`
	Summary       string                 `json:"summary"`
	CoverKey      string                 `json:"coverKey,omitempty"`
	PriceCents    int64                  `json:"priceCents"`
	VIPPriceCents int64                  `json:"vipPriceCents"`
	Currency      string                 `json:"currency"`
	Status        string                 `json:"status,omitempty"`
	Chapters      []CourseChapterRequest `json:"chapters"`
}

type UpdatePaidOfferingRequest struct {
	Title         *string                 `json:"title,omitempty"`
	Summary       *string                 `json:"summary,omitempty"`
	CoverKey      *string                 `json:"coverKey,omitempty"`
	PriceCents    *int64                  `json:"priceCents,omitempty"`
	VIPPriceCents *int64                  `json:"vipPriceCents,omitempty"`
	Currency      *string                 `json:"currency,omitempty"`
	Status        *string                 `json:"status,omitempty"`
	Chapters      *[]CourseChapterRequest `json:"chapters,omitempty"`
}

type PaidOfferingData struct {
	OfferingID          string              `json:"offeringId"`
	CreatorAccountID    string              `json:"creatorAccountId"`
	CreatorUID          int64               `json:"creatorUid"`
	Kind                string              `json:"kind"`
	Title               string              `json:"title"`
	Summary             string              `json:"summary"`
	CoverKey            string              `json:"coverKey"`
	PriceCents          int64               `json:"priceCents"`
	VIPPriceCents       int64               `json:"vipPriceCents"`
	EffectivePriceCents int64               `json:"effectivePriceCents"`
	VIPDiscountApplied  bool                `json:"vipDiscountApplied"`
	Currency            string              `json:"currency"`
	Status              string              `json:"status"`
	Owned               bool                `json:"owned"`
	PurchaseCount       int64               `json:"purchaseCount"`
	Chapters            []CourseChapterData `json:"chapters"`
	CreatedAt           int64               `json:"createdAt"`
	UpdatedAt           int64               `json:"updatedAt"`
}

type PurchasePaidOfferingRequest struct {
	CouponID       string `json:"couponId,omitempty"`
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

type PaidPurchaseData struct {
	PurchaseID          string `json:"purchaseId"`
	BuyerAccountID      string `json:"buyerAccountId"`
	OfferingID          string `json:"offeringId"`
	CreatorAccountID    string `json:"creatorAccountId"`
	GrossPriceCents     int64  `json:"grossPriceCents"`
	VIPDiscountApplied  bool   `json:"vipDiscountApplied"`
	CouponID            string `json:"couponId"`
	CouponDiscountCents int64  `json:"couponDiscountCents"`
	PaidCents           int64  `json:"paidCents"`
	Currency            string `json:"currency"`
	SettlementTxID      string `json:"settlementTxId"`
	CreatedAt           int64  `json:"createdAt"`
}

type PurchasePaidOfferingData struct {
	Purchase   PaidPurchaseData `json:"purchase"`
	Offering   PaidOfferingData `json:"offering"`
	Idempotent bool             `json:"idempotent"`
}

type ChapterProgressData struct {
	ChapterID       string `json:"chapterId"`
	PositionSeconds int    `json:"positionSeconds"`
	Completed       bool   `json:"completed"`
	UpdatedAt       int64  `json:"updatedAt"`
}

type CourseProgressData struct {
	OfferingID        string                         `json:"offeringId"`
	CompletedChapters map[string]ChapterProgressData `json:"completedChapters"`
	CompletionPercent int                            `json:"completionPercent"`
	LastChapterID     string                         `json:"lastChapterId"`
	UpdatedAt         int64                          `json:"updatedAt"`
}

type PurchasedOfferingItemData struct {
	Purchase PaidPurchaseData    `json:"purchase"`
	Offering PaidOfferingData    `json:"offering"`
	Progress *CourseProgressData `json:"progress,omitempty"`
}

type UpdateCourseProgressRequest struct {
	ChapterID       string `json:"chapterId"`
	PositionSeconds int    `json:"positionSeconds"`
	Completed       bool   `json:"completed"`
}

// --- Group 3: Digital Decoration Mall DTOs ---

type CreateMallSKURequest struct {
	SKUID                   string   `json:"skuId,omitempty"`
	Title                   string   `json:"title"`
	Description             string   `json:"description"`
	CoverKey                string   `json:"coverKey,omitempty"`
	BundleType              string   `json:"bundleType"`
	DecorationItemIDs       []string `json:"decorationItemIds"`
	GrantDurationDays       int      `json:"grantDurationDays"`
	PriceCents              int64    `json:"priceCents"`
	VIPPriceCents           int64    `json:"vipPriceCents"`
	Currency                string   `json:"currency"`
	StockLimit              int64    `json:"stockLimit"`
	CoBrandCreatorAccountID string   `json:"coBrandCreatorAccountId,omitempty"`
	CoBrandSplitBps         int      `json:"coBrandSplitBps"`
	Active                  *bool    `json:"active,omitempty"`
}

type UpdateMallSKURequest struct {
	Title                   *string   `json:"title,omitempty"`
	Description             *string   `json:"description,omitempty"`
	CoverKey                *string   `json:"coverKey,omitempty"`
	BundleType              *string   `json:"bundleType,omitempty"`
	DecorationItemIDs       *[]string `json:"decorationItemIds,omitempty"`
	GrantDurationDays       *int      `json:"grantDurationDays,omitempty"`
	PriceCents              *int64    `json:"priceCents,omitempty"`
	VIPPriceCents           *int64    `json:"vipPriceCents,omitempty"`
	Currency                *string   `json:"currency,omitempty"`
	StockLimit              *int64    `json:"stockLimit,omitempty"`
	CoBrandCreatorAccountID *string   `json:"coBrandCreatorAccountId,omitempty"`
	CoBrandSplitBps         *int      `json:"coBrandSplitBps,omitempty"`
	Active                  *bool     `json:"active,omitempty"`
}

type MallSKUData struct {
	SKUID                   string   `json:"skuId"`
	Title                   string   `json:"title"`
	Description             string   `json:"description"`
	CoverKey                string   `json:"coverKey"`
	BundleType              string   `json:"bundleType"`
	DecorationItemIDs       []string `json:"decorationItemIds"`
	GrantDurationDays       int      `json:"grantDurationDays"`
	PriceCents              int64    `json:"priceCents"`
	VIPPriceCents           int64    `json:"vipPriceCents"`
	EffectivePriceCents     int64    `json:"effectivePriceCents"`
	VIPDiscountApplied      bool     `json:"vipDiscountApplied"`
	Currency                string   `json:"currency"`
	StockLimit              int64    `json:"stockLimit"`
	StockSold               int64    `json:"stockSold"`
	StockRemaining          int64    `json:"stockRemaining"`
	SoldOut                 bool     `json:"soldOut"`
	CoBrandCreatorAccountID string   `json:"coBrandCreatorAccountId"`
	CoBrandSplitBps         int      `json:"coBrandSplitBps"`
	Active                  bool     `json:"active"`
	CreatedAt               int64    `json:"createdAt"`
	UpdatedAt               int64    `json:"updatedAt"`
}

type PurchaseMallSKURequest struct {
	IdempotencyKey string `json:"idempotencyKey,omitempty"`
}

type DecorationGrantResultData struct {
	ItemID    string `json:"itemId"`
	Slot      string `json:"slot"`
	GrantedAt int64  `json:"grantedAt"`
	ExpiresAt int64  `json:"expiresAt"`
}

type MallOrderData struct {
	OrderID                 string                      `json:"orderId"`
	BuyerAccountID          string                      `json:"buyerAccountId"`
	SKUID                   string                      `json:"skuId"`
	SKUTitle                string                      `json:"skuTitle"`
	DecorationItemIDs       []string                    `json:"decorationItemIds"`
	GrantDurationDays       int                         `json:"grantDurationDays"`
	AmountCents             int64                       `json:"amountCents"`
	Currency                string                      `json:"currency"`
	VIPDiscountApplied      bool                        `json:"vipDiscountApplied"`
	CoBrandCreatorAccountID string                      `json:"coBrandCreatorAccountId"`
	CoBrandShareCents       int64                       `json:"coBrandShareCents"`
	SettlementTxID          string                      `json:"settlementTxId"`
	Status                  string                      `json:"status"`
	GrantResults            []DecorationGrantResultData `json:"grantResults"`
	CreatedAt               int64                       `json:"createdAt"`
	UpdatedAt               int64                       `json:"updatedAt"`
}

type PurchaseMallSKUData struct {
	Order      MallOrderData `json:"order"`
	Idempotent bool          `json:"idempotent"`
}

// --- Group 4: Creator Showcase & Fulfillment DTOs ---

type CreateShowcaseProductRequest struct {
	Kind            string   `json:"kind"`
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	ImageKeys       []string `json:"imageKeys"`
	DigitalAssetKey string   `json:"digitalAssetKey,omitempty"`
	PriceCents      int64    `json:"priceCents"`
	Currency        string   `json:"currency"`
	TotalStock      int64    `json:"totalStock"`
	Active          *bool    `json:"active,omitempty"`
}

type UpdateShowcaseProductRequest struct {
	Title           *string   `json:"title,omitempty"`
	Description     *string   `json:"description,omitempty"`
	ImageKeys       *[]string `json:"imageKeys,omitempty"`
	DigitalAssetKey *string   `json:"digitalAssetKey,omitempty"`
	PriceCents      *int64    `json:"priceCents,omitempty"`
	Currency        *string   `json:"currency,omitempty"`
	TotalStock      *int64    `json:"totalStock,omitempty"`
	Active          *bool     `json:"active,omitempty"`
}

type ShowcaseProductData struct {
	ProductID        string   `json:"productId"`
	CreatorAccountID string   `json:"creatorAccountId"`
	CreatorUID       int64    `json:"creatorUid"`
	Kind             string   `json:"kind"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	ImageKeys        []string `json:"imageKeys"`
	DigitalAssetKey  string   `json:"digitalAssetKey,omitempty"`
	PriceCents       int64    `json:"priceCents"`
	Currency         string   `json:"currency"`
	TotalStock       int64    `json:"totalStock"`
	ReservedStock    int64    `json:"reservedStock"`
	SoldStock        int64    `json:"soldStock"`
	AvailableStock   int64    `json:"availableStock"`
	Active           bool     `json:"active"`
	CreatedAt        int64    `json:"createdAt"`
	UpdatedAt        int64    `json:"updatedAt"`
}

type CreatorSummaryData struct {
	UID      int64  `json:"uid"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type CreatorShowcaseData struct {
	Creator  CreatorSummaryData    `json:"creator"`
	Products []ShowcaseProductData `json:"products"`
}

type ShowcaseUploadSessionRequest struct {
	Purpose     string `json:"purpose"`
	ContentType string `json:"contentType"`
	MaxBytes    int64  `json:"maxBytes,omitempty"`
}

type ShowcaseUploadSessionData struct {
	AssetKey  string            `json:"assetKey"`
	UploadURL string            `json:"uploadUrl"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt int64             `json:"expiresAt"`
}

type CreateShowcaseOrderRequest struct {
	ProductID       string `json:"productId"`
	Quantity        int64  `json:"quantity"`
	ShippingAddress string `json:"shippingAddress,omitempty"`
}

type ShowcaseOrderData struct {
	OrderID              string `json:"orderId"`
	ProductID            string `json:"productId"`
	ProductTitle         string `json:"productTitle"`
	CreatorAccountID     string `json:"creatorAccountId"`
	BuyerAccountID       string `json:"buyerAccountId"`
	Kind                 string `json:"kind"`
	Quantity             int64  `json:"quantity"`
	UnitPriceCents       int64  `json:"unitPriceCents"`
	TotalCents           int64  `json:"totalCents"`
	Currency             string `json:"currency"`
	Status               string `json:"status"`
	ShippingAddress      string `json:"shippingAddress"`
	TrackingCarrier      string `json:"trackingCarrier"`
	TrackingNumber       string `json:"trackingNumber"`
	SettlementTxID       string `json:"settlementTxId"`
	ReservationExpiresAt int64  `json:"reservationExpiresAt"`
	PaidAt               int64  `json:"paidAt"`
	ShippedAt            int64  `json:"shippedAt"`
	DeliveredAt          int64  `json:"deliveredAt"`
	CompletedAt          int64  `json:"completedAt"`
	CreatedAt            int64  `json:"createdAt"`
	UpdatedAt            int64  `json:"updatedAt"`
}

type UpdateFulfillmentRequest struct {
	Status          string `json:"status"`
	TrackingCarrier string `json:"trackingCarrier,omitempty"`
	TrackingNumber  string `json:"trackingNumber,omitempty"`
}

type DigitalDownloadData struct {
	OrderID     string            `json:"orderId"`
	AssetKey    string            `json:"assetKey"`
	DownloadURL string            `json:"downloadUrl"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	ExpiresAt   int64             `json:"expiresAt"`
}

// --- Conversion Helpers ---

func toVIPPlanData(p api.VIPPlan) VIPPlanData {
	return VIPPlanData{
		PlanID:             p.PlanID,
		Name:               p.Name,
		BillingMonths:      p.BillingMonths,
		PriceCents:         p.PriceCents,
		Currency:           p.Currency,
		MonthlyCoins:       p.MonthlyCoins,
		MonthlyCouponCents: p.MonthlyCouponCents,
		Active:             p.Active,
		CreatedAt:          p.CreatedAt,
		UpdatedAt:          p.UpdatedAt,
	}
}

func toVIPSubscriptionData(s api.VIPSubscription) VIPSubscriptionData {
	return VIPSubscriptionData{
		AccountID:          s.AccountID,
		PlanID:             s.PlanID,
		PlanName:           s.PlanName,
		BillingMonths:      s.BillingMonths,
		PriceCents:         s.PriceCents,
		Currency:           s.Currency,
		MonthlyCoins:       s.MonthlyCoins,
		MonthlyCouponCents: s.MonthlyCouponCents,
		Status:             s.Status,
		AutoRenew:          s.AutoRenew,
		CurrentPeriodStart: s.CurrentPeriodStart,
		CurrentPeriodEnd:   s.CurrentPeriodEnd,
		GraceEndsAt:        s.GraceEndsAt,
		LastBenefitMonth:   s.LastBenefitMonth,
		CanceledAt:         s.CanceledAt,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
	}
}

func toCouponData(c api.DiscountCoupon) DiscountCouponData {
	return DiscountCouponData{
		CouponID:    c.CouponID,
		AmountCents: c.AmountCents,
		Currency:    c.Currency,
		Source:      c.Source,
		MonthKey:    c.MonthKey,
		ExpiresAt:   c.ExpiresAt,
		UsedAt:      c.UsedAt,
		UsedOrderID: c.UsedOrderID,
		CreatedAt:   c.CreatedAt,
	}
}

func toPaidOfferingData(o api.PaidOffering, owned, isCreator, isVIP bool) PaidOfferingData {
	eff := o.PriceCents
	vipApplied := false
	if isVIP && o.VIPPriceCents >= 0 && o.VIPPriceCents < o.PriceCents {
		eff = o.VIPPriceCents
		vipApplied = true
	}
	chapters := make([]CourseChapterData, len(o.Chapters))
	for i, c := range o.Chapters {
		locked := !owned && !isCreator && !c.IsTrialPreview
		chapters[i] = CourseChapterData{
			ChapterID:       c.ChapterID,
			Title:           c.Title,
			TargetKind:      c.TargetKind,
			TargetID:        c.TargetID,
			SortOrder:       c.SortOrder,
			IsTrialPreview:  c.IsTrialPreview,
			DurationSeconds: c.DurationSeconds,
			Locked:          locked,
		}
	}
	return PaidOfferingData{
		OfferingID:          o.OfferingID,
		CreatorAccountID:    o.CreatorAccountID,
		CreatorUID:          o.CreatorUID,
		Kind:                o.Kind,
		Title:               o.Title,
		Summary:             o.Summary,
		CoverKey:            o.CoverKey,
		PriceCents:          o.PriceCents,
		VIPPriceCents:       o.VIPPriceCents,
		EffectivePriceCents: eff,
		VIPDiscountApplied:  vipApplied,
		Currency:            o.Currency,
		Status:              o.Status,
		Owned:               owned,
		PurchaseCount:       o.PurchaseCount,
		Chapters:            chapters,
		CreatedAt:           o.CreatedAt,
		UpdatedAt:           o.UpdatedAt,
	}
}

func toPaidPurchaseData(p api.PaidPurchase) PaidPurchaseData {
	return PaidPurchaseData{
		PurchaseID:          p.PurchaseID,
		BuyerAccountID:      p.BuyerAccountID,
		OfferingID:          p.OfferingID,
		CreatorAccountID:    p.CreatorAccountID,
		GrossPriceCents:     p.GrossPriceCents,
		VIPDiscountApplied:  p.VIPDiscountApplied,
		CouponID:            p.CouponID,
		CouponDiscountCents: p.CouponDiscountCents,
		PaidCents:           p.PaidCents,
		Currency:            p.Currency,
		SettlementTxID:      p.SettlementTxID,
		CreatedAt:           p.CreatedAt,
	}
}

func toCourseProgressData(p api.CourseProgress) CourseProgressData {
	chs := make(map[string]ChapterProgressData, len(p.CompletedChapters))
	for k, v := range p.CompletedChapters {
		chs[k] = ChapterProgressData{
			ChapterID:       v.ChapterID,
			PositionSeconds: v.PositionSeconds,
			Completed:       v.Completed,
			UpdatedAt:       v.UpdatedAt,
		}
	}
	return CourseProgressData{
		OfferingID:        p.OfferingID,
		CompletedChapters: chs,
		CompletionPercent: p.CompletionPercent,
		LastChapterID:     p.LastChapterID,
		UpdatedAt:         p.UpdatedAt,
	}
}

func toMallSKUData(s api.MallSKU, isVIP bool) MallSKUData {
	eff := s.PriceCents
	vipApplied := false
	if isVIP && s.VIPPriceCents >= 0 && s.VIPPriceCents < s.PriceCents {
		eff = s.VIPPriceCents
		vipApplied = true
	}
	var rem int64 = -1
	soldOut := false
	if s.StockLimit > 0 {
		rem = s.StockLimit - s.StockSold
		if rem < 0 {
			rem = 0
		}
		soldOut = rem == 0
	}
	return MallSKUData{
		SKUID:                   s.SKUID,
		Title:                   s.Title,
		Description:             s.Description,
		CoverKey:                s.CoverKey,
		BundleType:              s.BundleType,
		DecorationItemIDs:       s.DecorationItemIDs,
		GrantDurationDays:       s.GrantDurationDays,
		PriceCents:              s.PriceCents,
		VIPPriceCents:           s.VIPPriceCents,
		EffectivePriceCents:     eff,
		VIPDiscountApplied:      vipApplied,
		Currency:                s.Currency,
		StockLimit:              s.StockLimit,
		StockSold:               s.StockSold,
		StockRemaining:          rem,
		SoldOut:                 soldOut,
		CoBrandCreatorAccountID: s.CoBrandCreatorAccountID,
		CoBrandSplitBps:         s.CoBrandSplitBps,
		Active:                  s.Active,
		CreatedAt:               s.CreatedAt,
		UpdatedAt:               s.UpdatedAt,
	}
}

func toMallOrderData(o api.MallOrder) MallOrderData {
	grants := make([]DecorationGrantResultData, len(o.GrantResults))
	for i, g := range o.GrantResults {
		grants[i] = DecorationGrantResultData{
			ItemID:    g.ItemID,
			Slot:      g.Slot,
			GrantedAt: g.GrantedAt,
			ExpiresAt: g.ExpiresAt,
		}
	}
	return MallOrderData{
		OrderID:                 o.OrderID,
		BuyerAccountID:          o.BuyerAccountID,
		SKUID:                   o.SKUID,
		SKUTitle:                o.SKUTitle,
		DecorationItemIDs:       o.DecorationItemIDs,
		GrantDurationDays:       o.GrantDurationDays,
		AmountCents:             o.AmountCents,
		Currency:                o.Currency,
		VIPDiscountApplied:      o.VIPDiscountApplied,
		CoBrandCreatorAccountID: o.CoBrandCreatorAccountID,
		CoBrandShareCents:       o.CoBrandShareCents,
		SettlementTxID:          o.SettlementTxID,
		Status:                  o.Status,
		GrantResults:            grants,
		CreatedAt:               o.CreatedAt,
		UpdatedAt:               o.UpdatedAt,
	}
}

func toShowcaseProductData(p api.ShowcaseProduct, includeDigitalKey bool) ShowcaseProductData {
	dk := ""
	if includeDigitalKey {
		dk = p.DigitalAssetKey
	}
	return ShowcaseProductData{
		ProductID:        p.ProductID,
		CreatorAccountID: p.CreatorAccountID,
		CreatorUID:       p.CreatorUID,
		Kind:             p.Kind,
		Title:            p.Title,
		Description:      p.Description,
		ImageKeys:        p.ImageKeys,
		DigitalAssetKey:  dk,
		PriceCents:       p.PriceCents,
		Currency:         p.Currency,
		TotalStock:       p.TotalStock,
		ReservedStock:    p.ReservedStock,
		SoldStock:        p.SoldStock,
		AvailableStock:   p.AvailableStock(),
		Active:           p.Active,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}

func toShowcaseOrderData(o api.ShowcaseOrder) ShowcaseOrderData {
	return ShowcaseOrderData{
		OrderID:              o.OrderID,
		ProductID:            o.ProductID,
		ProductTitle:         o.ProductTitle,
		CreatorAccountID:     o.CreatorAccountID,
		BuyerAccountID:       o.BuyerAccountID,
		Kind:                 o.Kind,
		Quantity:             o.Quantity,
		UnitPriceCents:       o.UnitPriceCents,
		TotalCents:           o.TotalCents,
		Currency:             o.Currency,
		Status:               o.Status,
		ShippingAddress:      o.ShippingAddress,
		TrackingCarrier:      o.TrackingCarrier,
		TrackingNumber:       o.TrackingNumber,
		SettlementTxID:       o.SettlementTxID,
		ReservationExpiresAt: o.ReservationExpiresAt,
		PaidAt:               o.PaidAt,
		ShippedAt:            o.ShippedAt,
		DeliveredAt:          o.DeliveredAt,
		CompletedAt:          o.CompletedAt,
		CreatedAt:            o.CreatedAt,
		UpdatedAt:            o.UpdatedAt,
	}
}
