// Package api defines the storage-neutral domain models, sentinel errors,
// unnamed-struct cross-leaf ports, and persistence contract owned by
// domains.storefront.
package api

import (
	"context"
	"errors"
	"strings"
)

const (
	// VIP subscription statuses.
	VIPStatusActive      = "active"
	VIPStatusGracePeriod = "grace_period"
	VIPStatusExpired     = "expired"
	VIPStatusCanceled    = "canceled"

	// Coupon sources.
	CouponSourceVIPMonthly = "vip_monthly"
	CouponSourceAdmin      = "admin"

	// Paid offering kinds and statuses.
	OfferingKindPaidColumn  = "paid_column"
	OfferingKindVideoCourse = "video_course"
	OfferingKindPPV         = "ppv"

	OfferingStatusDraft     = "draft"
	OfferingStatusPublished = "published"
	OfferingStatusArchived  = "archived"

	// Paid chapter target kinds.
	ChapterTargetArticle = "article"
	ChapterTargetVideo   = "video"

	// Decoration mall SKU bundle types and order statuses.
	BundleTypeSet          = "set"
	BundleTypeAvatarFrame  = "avatar_frame"
	BundleTypeStickerPack  = "sticker_pack"
	BundleTypeSingle       = "single"

	MallOrderStatusPaid         = "paid"
	MallOrderStatusGranted      = "granted"
	MallOrderStatusGrantPending = "grant_pending"
	MallOrderStatusRefunded     = "refunded"

	// Creator showcase product kinds and order statuses.
	ShowcaseKindPhysicalMerch = "physical_merch"
	ShowcaseKindDigitalGood   = "digital_good"

	ShowcaseOrderStatusReserved  = "reserved"
	ShowcaseOrderStatusPaid      = "paid"
	ShowcaseOrderStatusPreparing = "preparing"
	ShowcaseOrderStatusShipped   = "shipped"
	ShowcaseOrderStatusDelivered = "delivered"
	ShowcaseOrderStatusCompleted = "completed"
	ShowcaseOrderStatusCanceled  = "canceled"
	ShowcaseOrderStatusExpired   = "expired"
	ShowcaseOrderStatusRefunded  = "refunded"

	// Asset upload purposes owned/consumed by storefront.
	PurposeMerchImage    = "merch-image"
	PurposeCommerceAsset = "commerce-asset"
	PurposeCommerceCover = "commerce-cover"

	// Settlement categories and counterparty identifiers.
	SettlementRecipientPlatform = "system:platform"
	SettlementCategoryVIP       = "vip_subscription"
	SettlementCategoryPaid      = "paid_content"
	SettlementCategoryMall      = "mall_decoration"
	SettlementCategoryShowcase  = "creator_showcase"
	CoinCounterpartyTreasury    = "system:treasury"
	CoinReasonVIPMonthlyGrant   = "vip_monthly_grant"

	// Heavy background job kinds & schedules (hyphenated to stay disjoint from locale namespace).
	JobKindSweepVIPSubscriptions     = "storefront.sweep-vip-subscriptions"
	JobKindSweepShowcaseReservations = "storefront.sweep-showcase-reservations"
	JobKindRetryDecorationGrant      = "storefront.retry-decoration-grant"
	ScheduleIDVIPSweep               = "storefront.vip-sweep-schedule"
	ScheduleIDShowcaseSweep          = "storefront.showcase-reservation-sweep-schedule"

	// Validation bounds.
	MaxTitleRunes       = 120
	MaxSummaryRunes     = 2000
	MaxAddressRunes     = 500
	MaxTrackingRunes    = 120
	MaxChaptersPerCourse = 200
	MaxImagesPerProduct = 12
	MaxOrderQuantity    = 99
	MaxUploadBytesImage = 10 << 20  // 10 MiB
	MaxUploadBytesAsset = 512 << 20 // 512 MiB
)

var (
	ErrDisabled                 = errors.New("storefront disabled by runtime config")
	ErrInvalidInput             = errors.New("invalid storefront input")
	ErrForbidden                = errors.New("storefront action forbidden")
	ErrAssetOwnershipMismatch   = errors.New("asset ownership mismatch")
	ErrInsufficientFunds        = errors.New("insufficient wallet funds")
	ErrSettlementFailed         = errors.New("settlement execution failed")
	ErrPlanNotFound             = errors.New("vip plan not found")
	ErrPlanInactive             = errors.New("vip plan is inactive")
	ErrSubscriptionNotFound     = errors.New("vip subscription not found")
	ErrCouponNotFound           = errors.New("discount coupon not found")
	ErrCouponUnavailable        = errors.New("discount coupon is already used, expired, or currency-mismatched")
	ErrOfferingNotFound         = errors.New("paid offering not found")
	ErrOfferingNotPublished     = errors.New("paid offering is not published")
	ErrAlreadyPurchased         = errors.New("offering already purchased")
	ErrCannotBuyOwnOffering     = errors.New("creator cannot purchase own offering")
	ErrChapterNotFound          = errors.New("course chapter not found")
	ErrOfferingNotOwned         = errors.New("offering is not owned and chapter is not a trial preview")
	ErrSKUNotFound              = errors.New("mall decoration sku not found")
	ErrSKUInactive              = errors.New("mall decoration sku is inactive")
	ErrOutOfStock               = errors.New("item is out of stock")
	ErrInvalidDecorationItems   = errors.New("invalid or inactive decoration items")
	ErrProductNotFound          = errors.New("showcase product not found")
	ErrProductInactive          = errors.New("showcase product is inactive")
	ErrProductLimitReached      = errors.New("creator showcase product limit reached")
	ErrProductHasActiveOrders   = errors.New("showcase product has active reserved orders")
	ErrCannotBuyOwnProduct      = errors.New("creator cannot purchase own showcase product")
	ErrOrderNotFound            = errors.New("showcase order not found")
	ErrOrderExpired             = errors.New("showcase order reservation has expired")
	ErrInvalidOrderTransition   = errors.New("invalid showcase order status transition")
	ErrDigitalDownloadUnavail   = errors.New("digital download unavailable for this order")
	ErrStorageUnavailable       = errors.New("storefront storage unavailable")
)

// ValidOfferingKind reports whether kind is a supported paid content offering kind.
func ValidOfferingKind(kind string) bool {
	switch kind {
	case OfferingKindPaidColumn, OfferingKindVideoCourse, OfferingKindPPV:
		return true
	default:
		return false
	}
}

// ValidOfferingStatus reports whether status is a supported paid offering lifecycle status.
func ValidOfferingStatus(status string) bool {
	switch status {
	case OfferingStatusDraft, OfferingStatusPublished, OfferingStatusArchived:
		return true
	default:
		return false
	}
}

// ValidChapterTargetKind reports whether kind is a valid chapter target kind.
func ValidChapterTargetKind(kind string) bool {
	return kind == ChapterTargetArticle || kind == ChapterTargetVideo
}

// ValidBundleType reports whether t is a supported mall decoration bundle type.
func ValidBundleType(t string) bool {
	switch t {
	case BundleTypeSet, BundleTypeAvatarFrame, BundleTypeStickerPack, BundleTypeSingle:
		return true
	default:
		return false
	}
}

// ValidShowcaseKind reports whether kind is a supported creator showcase product kind.
func ValidShowcaseKind(kind string) bool {
	return kind == ShowcaseKindPhysicalMerch || kind == ShowcaseKindDigitalGood
}

// ValidUploadPurpose reports whether purpose is allowed on the storefront upload-sessions endpoint.
func ValidUploadPurpose(purpose string) bool {
	switch purpose {
	case PurposeMerchImage, PurposeCommerceAsset, PurposeCommerceCover:
		return true
	default:
		return false
	}
}

// NormalizeID trims an identifier string.
func NormalizeID(raw string) string {
	return strings.TrimSpace(raw)
}

// --- Narrow Cross-Leaf Consumed Ports (unnamed struct aliases; ZERO cross-leaf Go imports) ---

// SettlementLeg structurally matches commerce.settlement@1.0.0.
type SettlementLeg = struct {
	RecipientAccountID string
	Role               string
	AmountCents        int64
}

// ChargeBuyerInput structurally matches commerce.settlement@1.0.0.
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

// SettlementResult structurally matches commerce.settlement@1.0.0.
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

// EscrowFreezeInput structurally matches commerce.settlement@1.0.0.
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

// EscrowReleaseInput structurally matches commerce.settlement@1.0.0.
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

// EscrowRefundInput structurally matches commerce.settlement@1.0.0.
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

// DecorationCatalogSummary structurally matches decorations.grants@1.0.0.
type DecorationCatalogSummary = struct {
	ItemID     string
	Slot       string
	Name       string
	AssetKey   string
	ColorHex   string
	FreeForAll bool
	Active     bool
}

// GrantItemsInput structurally matches decorations.grants@1.0.0.
type GrantItemsInput = struct {
	AccountID    string
	ItemIDs      []string
	DurationDays int
	Source       string
	Now          int64
}

// DecorationGrantResult structurally matches decorations.grants@1.0.0.
type DecorationGrantResult = struct {
	ItemID    string
	Slot      string
	GrantedAt int64
	ExpiresAt int64
}

// DecorationGrantPort structurally matches decorations.grants@1.0.0.
type DecorationGrantPort interface {
	BatchCatalogItems(ctx context.Context, itemIDs []string) (map[string]DecorationCatalogSummary, error)
	GrantItems(ctx context.Context, in GrantItemsInput) ([]DecorationGrantResult, error)
	RevokeItems(ctx context.Context, accountID string, itemIDs []string) (int, error)
}

// CoinTransferInput structurally matches growth.coins@1.0.0.
type CoinTransferInput = struct {
	AccountID      string
	Counterparty   string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// CoinTransferResult structurally matches growth.coins@1.0.0.
type CoinTransferResult = struct {
	EntryID      string
	TxID         string
	BalanceAfter int64
	Idempotent   bool
}

// CoinBalance structurally matches growth.coins@1.0.0.
type CoinBalance = struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}

// CoinLedgerPort structurally matches growth.coins@1.0.0.
type CoinLedgerPort interface {
	Credit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	Debit(ctx context.Context, in CoinTransferInput) (CoinTransferResult, error)
	GetBalance(ctx context.Context, accountID string) (CoinBalance, error)
}

// AnalyticsCollectorSpec structurally matches analytics.collectors@1.
type AnalyticsCollectorSpec = struct {
	Name    string
	Collect func(ctx context.Context, dayKey string) (map[string]int64, error)
}

// AnalyticsCollectorSink structurally matches analytics.collectors@1 receiver.
type AnalyticsCollectorSink interface {
	AddCollector(AnalyticsCollectorSpec) error
}

// AccountSummary structurally matches accounts.directory@1.0.0.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.0.0.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.0.0.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.0.0.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.0.0.
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// PurposeUploadSigner structurally matches assets.purpose-upload@1.0.0.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// AssetReferences structurally matches assets.references@1.0.0.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}

// NoticeEvent structurally matches notifications.inbox@1.0.0.
type NoticeEvent = struct {
	RecipientAccountID string
	Category           string
	EventType          string
	ActorAccountID     string
	ActorUID           int64
	TargetKind         string
	TargetID           string
	Title              string
	Summary            string
	LinkPath           string
	Priority           string
}

// FanoutEvent structurally matches notifications.inbox@1.0.0.
type FanoutEvent = struct {
	AuthorAccountID       string
	AuthorUID             int64
	EventType             string
	TargetKind            string
	TargetID              string
	Title                 string
	Summary               string
	LinkPath              string
	ExplicitSubscriberIDs []string
	UseSpecialFollowers   bool
}

// NotificationInbox structurally matches notifications.inbox@1.0.0.
type NotificationInbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
}

// --- Pure Domain Models (ZERO json/store tags) ---

// VIPPlan defines a platform VIP / Big Member subscription tier.
type VIPPlan struct {
	PlanID             string
	Name               string
	BillingMonths      int
	PriceCents         int64
	Currency           string
	MonthlyCoins       int64
	MonthlyCouponCents int64
	Active             bool
	CreatedAt          int64
	UpdatedAt          int64
}

// CreateVIPPlanInput defines admin inputs to create a VIP plan.
type CreateVIPPlanInput struct {
	PlanID             string
	Name               string
	BillingMonths      int
	PriceCents         int64
	Currency           string
	MonthlyCoins       int64
	MonthlyCouponCents int64
	Active             bool
	Now                int64
}

// UpdateVIPPlanInput defines optional admin patch fields for a VIP plan.
type UpdateVIPPlanInput struct {
	PlanID             string
	Name               *string
	BillingMonths      *int
	PriceCents         *int64
	Currency           *string
	MonthlyCoins       *int64
	MonthlyCouponCents *int64
	Active             *bool
	Now                int64
}

// VIPSubscription captures an account's platform VIP membership state.
type VIPSubscription struct {
	AccountID          string
	PlanID             string
	PlanName           string
	BillingMonths      int
	PriceCents         int64
	Currency           string
	MonthlyCoins       int64
	MonthlyCouponCents int64
	Status             string // active | grace_period | expired | canceled
	AutoRenew          bool
	CurrentPeriodStart int64
	CurrentPeriodEnd   int64
	GraceEndsAt        int64
	LastBenefitMonth   string // YYYY-MM
	CanceledAt         int64
	CreatedAt          int64
	UpdatedAt          int64
}

// IsEffectiveVIP reports whether sub currently grants active VIP privileges at nowMillis.
func IsEffectiveVIP(sub VIPSubscription, nowMillis int64) bool {
	switch sub.Status {
	case VIPStatusActive, VIPStatusCanceled:
		return sub.CurrentPeriodEnd > nowMillis
	case VIPStatusGracePeriod:
		return sub.GraceEndsAt > nowMillis
	default:
		return false
	}
}

// SubscribeVIPInput carries buyer subscription/renewal parameters.
type SubscribeVIPInput struct {
	AccountID      string
	PlanID         string
	AutoRenew      bool
	IdempotencyKey string
	Now            int64
}

// SubscribeVIPOutcome reports the updated subscription and settlement transaction.
type SubscribeVIPOutcome struct {
	Subscription VIPSubscription
	TxID         string
	AmountCents  int64
	Currency     string
	Idempotent   bool
}

// CancelVIPInput carries VIP cancellation parameters.
type CancelVIPInput struct {
	AccountID string
	Immediate bool
	Now       int64
}

// DiscountCoupon represents a VIP monthly or promotional discount voucher.
type DiscountCoupon struct {
	CouponID    string
	AccountID   string
	AmountCents int64
	Currency    string
	Source      string
	MonthKey    string
	ExpiresAt   int64
	UsedAt      int64
	UsedOrderID string
	CreatedAt   int64
}

// ListCouponsQuery filters a user's coupons.
type ListCouponsQuery struct {
	AccountID string
	Status    string // "", "available", "used", "expired"
	Now       int64
	Page      int
	PageSize  int
}

// VIPSweepSummary summarizes one VIP renewal, expiry, and monthly benefit sweep pass.
type VIPSweepSummary struct {
	RenewedCount        int
	EnteredGraceCount   int
	ExpiredCount        int
	BenefitsDispatched  int
	BenefitFailureCount int
}

// CourseChapter describes one ordered unit inside a paid column, video course, or PPV offering.
type CourseChapter struct {
	ChapterID       string
	Title           string
	TargetKind      string // article | video
	TargetID        string
	SortOrder       int
	IsTrialPreview  bool
	DurationSeconds int
}

// PaidOffering represents a creator's paid column, video course, or single PPV item.
type PaidOffering struct {
	OfferingID       string
	CreatorAccountID string
	CreatorUID       int64
	Kind             string // paid_column | video_course | ppv
	Title            string
	Summary          string
	CoverKey         string
	PriceCents       int64
	VIPPriceCents    int64
	Currency         string
	Status           string // draft | published | archived
	Chapters         []CourseChapter
	PurchaseCount    int64
	CreatedAt        int64
	UpdatedAt        int64
}

// CreatePaidOfferingInput defines creator input for creating a paid offering.
type CreatePaidOfferingInput struct {
	CreatorAccountID string
	CreatorUID       int64
	Kind             string
	Title            string
	Summary          string
	CoverKey         string
	PriceCents       int64
	VIPPriceCents    int64
	Currency         string
	Status           string
	Chapters         []CourseChapter
	Now              int64
}

// UpdatePaidOfferingInput defines optional creator patch fields for a paid offering.
type UpdatePaidOfferingInput struct {
	OfferingID       string
	CreatorAccountID string
	Title            *string
	Summary          *string
	CoverKey         *string
	PriceCents       *int64
	VIPPriceCents    *int64
	Currency         *string
	Status           *string
	Chapters         []CourseChapter
	ChaptersSet      bool
	Now              int64
}

// ListPaidOfferingsQuery filters public or creator paid offerings.
type ListPaidOfferingsQuery struct {
	CreatorAccountID string
	Kind             string
	Status           string
	Page             int
	PageSize         int
}

// PaidPurchase records a buyer's permanent entitlement to a paid offering.
type PaidPurchase struct {
	PurchaseID          string
	BuyerAccountID      string
	OfferingID          string
	CreatorAccountID    string
	GrossPriceCents     int64
	VIPDiscountApplied  bool
	CouponID            string
	CouponDiscountCents int64
	PaidCents           int64
	Currency            string
	SettlementTxID      string
	IdempotencyKey      string
	CreatedAt           int64
}

// PurchasePaidOfferingInput defines buyer checkout parameters for a paid offering.
type PurchasePaidOfferingInput struct {
	BuyerAccountID string
	OfferingID     string
	CouponID       string
	IdempotencyKey string
	Now            int64
}

// PurchasePaidOfferingOutcome returns the resulting entitlement and payment outcome.
type PurchasePaidOfferingOutcome struct {
	Purchase   PaidPurchase
	Offering   PaidOffering
	Idempotent bool
}

// PurchasedOfferingView pairs a purchased offering with purchase metadata and course progress.
type PurchasedOfferingView struct {
	Purchase PaidPurchase
	Offering PaidOffering
	Progress *CourseProgress
}

// ChapterProgress records playback/reading progress for one course chapter.
type ChapterProgress struct {
	ChapterID       string
	PositionSeconds int
	Completed       bool
	UpdatedAt       int64
}

// CourseProgress stores per-user completion metrics for a paid offering.
type CourseProgress struct {
	AccountID         string
	OfferingID        string
	CompletedChapters map[string]ChapterProgress
	CompletionPercent int
	LastChapterID     string
	UpdatedAt         int64
}

// UpdateCourseProgressInput carries a learner's chapter progress checkpoint.
type UpdateCourseProgressInput struct {
	AccountID       string
	OfferingID      string
	ChapterID       string
	PositionSeconds int
	Completed       bool
	Now             int64
}

// MallSKU defines one digital decoration bundle or limited-stock item in the mall.
type MallSKU struct {
	SKUID                   string
	Title                   string
	Description             string
	CoverKey                string
	BundleType              string // set | avatar_frame | sticker_pack | single
	DecorationItemIDs       []string
	GrantDurationDays       int // 0 = permanent
	PriceCents              int64
	VIPPriceCents           int64
	Currency                string
	StockLimit              int64 // 0 = unlimited
	StockSold               int64
	CoBrandCreatorAccountID string
	CoBrandSplitBps         int
	Active                  bool
	CreatedAt               int64
	UpdatedAt               int64
}

// CreateMallSKUInput carries admin input for creating a mall decoration SKU.
type CreateMallSKUInput struct {
	SKUID                   string
	Title                   string
	Description             string
	CoverKey                string
	BundleType              string
	DecorationItemIDs       []string
	GrantDurationDays       int
	PriceCents              int64
	VIPPriceCents           int64
	Currency                string
	StockLimit              int64
	CoBrandCreatorAccountID string
	CoBrandSplitBps         int
	Active                  bool
	Now                     int64
}

// UpdateMallSKUInput carries optional admin patch fields for a mall decoration SKU.
type UpdateMallSKUInput struct {
	SKUID                   string
	Title                   *string
	Description             *string
	CoverKey                *string
	BundleType              *string
	DecorationItemIDs       []string
	DecorationItemIDsSet    bool
	GrantDurationDays       *int
	PriceCents              *int64
	VIPPriceCents           *int64
	Currency                *string
	StockLimit              *int64
	CoBrandCreatorAccountID *string
	CoBrandSplitBps         *int
	Active                  *bool
	Now                     int64
}

// ListMallSKUsQuery filters decoration mall listings.
type ListMallSKUsQuery struct {
	BundleType      string
	IncludeInactive bool
	Page            int
	PageSize        int
}

// MallOrder records a buyer's decoration mall purchase and decoration grant results.
type MallOrder struct {
	OrderID                 string
	BuyerAccountID          string
	SKUID                   string
	SKUTitle                string
	DecorationItemIDs       []string
	GrantDurationDays       int
	AmountCents             int64
	Currency                string
	VIPDiscountApplied      bool
	CoBrandCreatorAccountID string
	CoBrandShareCents       int64
	SettlementTxID          string
	Status                  string // paid | granted | grant_pending | refunded
	GrantResults            []DecorationGrantResult
	IdempotencyKey          string
	CreatedAt               int64
	UpdatedAt               int64
}

// PurchaseMallSKUInput carries buyer purchase parameters for a decoration mall SKU.
type PurchaseMallSKUInput struct {
	BuyerAccountID string
	SKUID          string
	IdempotencyKey string
	Now            int64
}

// PurchaseMallSKUOutcome returns the created mall order and idempotency flag.
type PurchaseMallSKUOutcome struct {
	Order      MallOrder
	Idempotent bool
}

// ShowcaseProduct represents a creator's physical merch item or downloadable digital good.
type ShowcaseProduct struct {
	ProductID        string
	CreatorAccountID string
	CreatorUID       int64
	Kind             string // physical_merch | digital_good
	Title            string
	Description      string
	ImageKeys        []string
	DigitalAssetKey  string
	PriceCents       int64
	Currency         string
	TotalStock       int64
	ReservedStock    int64
	SoldStock        int64
	Active           bool
	CreatedAt        int64
	UpdatedAt        int64
}

// AvailableStock returns the remaining unreserved, unsold stock count.
func (p ShowcaseProduct) AvailableStock() int64 {
	avail := p.TotalStock - p.ReservedStock - p.SoldStock
	if avail < 0 {
		return 0
	}
	return avail
}

// CreateShowcaseProductInput carries creator input to list a showcase product.
type CreateShowcaseProductInput struct {
	CreatorAccountID string
	CreatorUID       int64
	Kind             string
	Title            string
	Description      string
	ImageKeys        []string
	DigitalAssetKey  string
	PriceCents       int64
	Currency         string
	TotalStock       int64
	Active           bool
	Now              int64
}

// UpdateShowcaseProductInput carries optional creator patch fields for a showcase product.
type UpdateShowcaseProductInput struct {
	ProductID        string
	CreatorAccountID string
	Title            *string
	Description      *string
	ImageKeys        []string
	ImageKeysSet     bool
	DigitalAssetKey  *string
	PriceCents       *int64
	Currency         *string
	TotalStock       *int64
	Active           *bool
	Now              int64
}

// ListShowcaseProductsQuery filters creator or public showcase listings.
type ListShowcaseProductsQuery struct {
	CreatorAccountID string
	CreatorUID       int64
	Kind             string
	IncludeInactive  bool
	Page             int
	PageSize         int
}

// ShowcaseOrder records a buyer's order and fulfillment lifecycle for a showcase product.
type ShowcaseOrder struct {
	OrderID              string
	ProductID            string
	ProductTitle         string
	CreatorAccountID     string
	BuyerAccountID       string
	Kind                 string // physical_merch | digital_good
	Quantity             int64
	UnitPriceCents       int64
	TotalCents           int64
	Currency             string
	Status               string // reserved | paid | preparing | shipped | delivered | completed | canceled | expired | refunded
	ShippingAddress      string
	TrackingCarrier      string
	TrackingNumber       string
	SettlementTxID       string
	ReservationExpiresAt int64
	PaidAt               int64
	ShippedAt            int64
	DeliveredAt          int64
	CompletedAt          int64
	CreatedAt            int64
	UpdatedAt            int64
}

// CreateShowcaseOrderInput carries buyer order creation and stock reservation parameters.
type CreateShowcaseOrderInput struct {
	BuyerAccountID  string
	ProductID       string
	Quantity        int64
	ShippingAddress string
	Now             int64
}

// ListShowcaseOrdersQuery filters buyer or creator showcase orders.
type ListShowcaseOrdersQuery struct {
	BuyerAccountID   string
	CreatorAccountID string
	Status           string
	Page             int
	PageSize         int
}

// UpdateFulfillmentInput carries creator fulfillment progression inputs.
type UpdateFulfillmentInput struct {
	OrderID          string
	CreatorAccountID string
	Status           string // preparing | shipped | delivered
	TrackingCarrier  string
	TrackingNumber   string
	Now              int64
}

// DigitalDownloadGrant carries a short-lived presigned download grant for a digital good order.
type DigitalDownloadGrant struct {
	OrderID   string
	AssetKey  string
	URL       string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// ExportBundle carries all personal storefront records for dataexport.sources@1.
type ExportBundle struct {
	VIPSubscription  *VIPSubscription
	Coupons          []DiscountCoupon
	PaidOfferings    []PaidOffering
	PaidPurchases    []PaidPurchase
	CourseProgress   []CourseProgress
	MallOrders       []MallOrder
	ShowcaseProducts []ShowcaseProduct
	BuyerOrders      []ShowcaseOrder
	CreatorOrders    []ShowcaseOrder
}

// Store is the persistence and business contract provided as storefront.store@1.0.0.
type Store interface {
	// Platform VIP Plans, Subscriptions, Coupons & Worker Sweeps
	ListVIPPlans(ctx context.Context, includeInactive bool) ([]VIPPlan, error)
	CreateVIPPlan(ctx context.Context, in CreateVIPPlanInput) (VIPPlan, error)
	UpdateVIPPlan(ctx context.Context, in UpdateVIPPlanInput) (VIPPlan, error)
	DeleteVIPPlan(ctx context.Context, planID string) (bool, error)
	GetVIPSubscription(ctx context.Context, accountID string) (VIPSubscription, bool, error)
	IsAccountEffectiveVIP(ctx context.Context, accountID string, nowMillis int64) (bool, error)
	SubscribeVIP(ctx context.Context, in SubscribeVIPInput) (SubscribeVIPOutcome, error)
	CancelVIP(ctx context.Context, in CancelVIPInput) (VIPSubscription, error)
	ListCoupons(ctx context.Context, q ListCouponsQuery) ([]DiscountCoupon, int64, error)
	SweepVIPSubscriptions(ctx context.Context, nowMillis int64) (VIPSweepSummary, error)

	// Paid Columns, Video Courses & PPV
	CreatePaidOffering(ctx context.Context, in CreatePaidOfferingInput) (PaidOffering, error)
	UpdatePaidOffering(ctx context.Context, in UpdatePaidOfferingInput) (PaidOffering, error)
	DeletePaidOffering(ctx context.Context, creatorAccountID, offeringID string, now int64) (deleted bool, archived bool, err error)
	GetPaidOffering(ctx context.Context, offeringID string) (PaidOffering, bool, error)
	ListPaidOfferings(ctx context.Context, q ListPaidOfferingsQuery) ([]PaidOffering, int64, error)
	HasPaidOfferingAccess(ctx context.Context, buyerAccountID, offeringID string) (bool, error)
	FindOfferingByWork(ctx context.Context, workKind, workID string) (PaidOffering, bool, error)
	PurchasePaidOffering(ctx context.Context, in PurchasePaidOfferingInput) (PurchasePaidOfferingOutcome, error)
	ListPurchasedOfferings(ctx context.Context, buyerAccountID string, page, pageSize int) ([]PurchasedOfferingView, int64, error)
	UpdateCourseProgress(ctx context.Context, in UpdateCourseProgressInput) (CourseProgress, error)
	GetCourseProgress(ctx context.Context, accountID, offeringID string) (CourseProgress, bool, error)

	// Digital Decoration Mall
	ListMallSKUs(ctx context.Context, q ListMallSKUsQuery) ([]MallSKU, int64, error)
	GetMallSKU(ctx context.Context, skuID string) (MallSKU, bool, error)
	CreateMallSKU(ctx context.Context, in CreateMallSKUInput) (MallSKU, error)
	UpdateMallSKU(ctx context.Context, in UpdateMallSKUInput) (MallSKU, error)
	DeleteMallSKU(ctx context.Context, skuID string) (bool, error)
	PurchaseMallSKU(ctx context.Context, in PurchaseMallSKUInput) (PurchaseMallSKUOutcome, error)
	ListMallOrders(ctx context.Context, buyerAccountID string, page, pageSize int) ([]MallOrder, int64, error)
	RetryMallOrderGrant(ctx context.Context, orderID string, nowMillis int64) (MallOrder, error)

	// Creator Merch & Digital Goods Showcase
	CreateShowcaseProduct(ctx context.Context, in CreateShowcaseProductInput) (ShowcaseProduct, error)
	UpdateShowcaseProduct(ctx context.Context, in UpdateShowcaseProductInput) (ShowcaseProduct, error)
	DeleteShowcaseProduct(ctx context.Context, creatorAccountID, productID string, now int64) (deleted bool, archived bool, err error)
	GetShowcaseProduct(ctx context.Context, productID string) (ShowcaseProduct, bool, error)
	ListShowcaseProducts(ctx context.Context, q ListShowcaseProductsQuery) ([]ShowcaseProduct, int64, error)
	CreateShowcaseOrder(ctx context.Context, in CreateShowcaseOrderInput) (ShowcaseOrder, error)
	PayShowcaseOrder(ctx context.Context, buyerAccountID, orderID string, now int64) (ShowcaseOrder, error)
	CancelShowcaseOrder(ctx context.Context, buyerAccountID, orderID string, now int64) (ShowcaseOrder, error)
	ConfirmShowcaseOrderReceipt(ctx context.Context, buyerAccountID, orderID string, now int64) (ShowcaseOrder, error)
	PresignShowcaseDigitalDownload(ctx context.Context, buyerAccountID, orderID string, now int64) (DigitalDownloadGrant, error)
	ListShowcaseOrders(ctx context.Context, q ListShowcaseOrdersQuery) ([]ShowcaseOrder, int64, error)
	UpdateShowcaseFulfillment(ctx context.Context, in UpdateFulfillmentInput) (ShowcaseOrder, error)
	SweepExpiredShowcaseReservations(ctx context.Context, nowMillis int64) (int, error)

	// Analytics, Data Export & Account Cleanup
	CollectAnalyticsCounters(ctx context.Context, dayKey string) (map[string]int64, error)
	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}
