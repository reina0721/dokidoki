// Package domain defines pure-value cross-leaf data transfer shapes shared across
// domain SPI capabilities without introducing leaf-to-leaf package imports or
// embedding business logic into contracts.
//
// Each shape is exported as a Go type alias (=) to an unnamed struct so providers
// and consumers enjoy compile-time structural identity across generated catalogs.
package domain

// AccountSummary carries canonical identity directory metadata (accounts.directory@1).
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// ProfileCard carries public user card display fields (profiles.cards@1).
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// UserPreferences carries user locale, motion, and history preferences (profiles.preferences@1).
type UserPreferences = struct {
	Locale        string
	Timezone      string
	UnitSystem    string
	ReducedMotion bool
	NoViewHistory bool
}

// InteractionPrivacy carries fine-grained social, download, and crawler policies (profiles.interaction-privacy@1).
type InteractionPrivacy = struct {
	TimelineRange                string
	AllowDirectMessage           string
	AllowMention                 string
	DefaultOriginalImageDownload string
	DefaultWatermarkEnabled      bool
	WatermarkText                string
	DisallowSearchIndexing       bool
	DisallowAICrawling           bool
}

// DirectUploadGrant carries a signed object-storage direct upload authorization (assets.purpose-upload@1).
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// ResolvedTagCard carries localized canonical tag metadata (tags.resolve@1).
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// BlockRuleSet carries an account's compiled blocking filter inputs (blocking.content-policy@1).
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ResolvedVideo carries resolved public/internal video identity metadata (videos.resolver@1).
type ResolvedVideo = struct {
	VideoUUID       string
	VideoID         int64
	ShortCode       string
	AuthorAccountID string
	AuthorUID       int64
	Published       bool
}

// ResolvedArticle carries resolved public/internal article identity metadata (articles.resolver@1).
type ResolvedArticle = struct {
	ArticleID       string
	ArticleNo       int64
	ShortCode       string
	Title           string
	CoverURL        string
	AuthorAccountID string
	AuthorUID       int64
	CircleID        string
	Published       bool
}

// CircleTemplateIssue carries one structured Flair template validation failure (circles.venue@1).
type CircleTemplateIssue = struct {
	Field string
	Code  string
}

// CircleVenueAccess summarizes circle state, viewer membership, and flair validation result (circles.venue@1).
type CircleVenueAccess = struct {
	Found          bool
	CircleID       string
	Slug           string
	Name           string
	Icon           string
	JoinMode       string
	Status         string
	OwnerAccountID string
	IsMember       bool
	MemberRole     string
	IsBanned       bool
	IsMuted        bool
	FlairID        string
	FlairExists    bool
	FlairName      string
	FlairColor     string
	TemplateValid  bool
	TemplateIssues []CircleTemplateIssue
	ValidatedProps map[string]string
}

// CircleModAuditRecord records an autonomous circle moderation action from articles onto circle-mod-logs (circles.venue@1).
type CircleModAuditRecord = struct {
	CircleID       string
	ActorAccountID string
	ActorUID       int64
	Action         string
	TargetType     string
	TargetID       string
	TargetUID      int64
	Reason         string
	Detail         string
	Now            int64
}

// CircleBoardPost projects a unified circle-mounted article into the legacy circle-posts wire contract (articles.circle-board@1).
type CircleBoardPost = struct {
	PostID          string
	ArticleNo       int64
	ShortCode       string
	CircleID        string
	FlairID         string
	CircleOnly      bool
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Body            string
	TemplateValues  map[string]string
	MediaKeys       []string
	TagIDs          []int64
	Status          string
	Pinned          bool
	Essence         bool
	EssenceCategory string
	Locked          bool
	Flagged         bool
	ReplyCount      int64
	LikeCount       int64
	ViewCount       int64
	HotScore        float64
	IPCountryCode   string
	IPRegionName    string
	LastRepliedAt   int64
	CreatedAt       int64
	UpdatedAt       int64
}

// CircleBoardCreateInput creates a circle-mounted post in domains.articles (articles.circle-board@1).
type CircleBoardCreateInput = struct {
	CircleID        string
	PrivateCircle   bool
	FlairID         string
	CircleOnly      bool
	AuthorAccountID string
	AuthorUID       int64
	Title           string
	Body            string
	TemplateValues  map[string]string
	MediaKeys       []string
	TagIDs          []int64
	Status          string
	Flagged         bool
	HotScore        float64
	IPCountryCode   string
	IPRegionName    string
	Now             int64
}

// CircleBoardUpdateInput updates a circle-mounted post in domains.articles (articles.circle-board@1).
type CircleBoardUpdateInput = struct {
	PostID            string
	ActorAccountID    string
	FlairID           *string
	Title             *string
	Body              *string
	TemplateValues    map[string]string
	TemplateValuesSet bool
	MediaKeys         []string
	MediaKeysSet      bool
	TagIDs            []int64
	TagIDsSet         bool
	Flagged           *bool
	Now               int64
}

// CircleBoardListQuery queries circle-mounted posts in domains.articles (articles.circle-board@1).
type CircleBoardListQuery = struct {
	CircleID        string
	FlairID         string
	EssenceOnly     bool
	EssenceCategory string
	Query           string
	ExcludedAuthors []string
	ExcludedTagIDs  []int64
	Sort            string
	Page            int
	PageSize        int
}

// CircleBoardEssenceResult returns curated circle essence articles and distinct essence categories (articles.circle-board@1).
type CircleBoardEssenceResult = struct {
	Posts      []CircleBoardPost
	Total      int64
	Categories []string
}

// VideoCard carries compact video card display metadata (videos.cards@1).
type VideoCard = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Duration        float64
	AuthorAccountID string
	AuthorUID       int64
}

// VideoAccessInfo carries video visibility, rating, parts, and comment policy metadata (videos.access@1).
type VideoAccessInfo = struct {
	VideoUUID         string
	VideoID           int64
	ShortCode         string
	AuthorAccountID   string
	AuthorUID         int64
	CoCreatorIDs      []string
	Status            string
	Visibility        string
	AgeRating         string
	YouthPoolApproved bool
	DurationSeconds   float64
	PartIDs           []string
	PartLinks         map[string]string
	CommentPolicyMode string
	CommentMinDays    int
}

// NoticeEvent carries one direct inbox notification payload (notifications.inbox@1).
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

// FanoutEvent carries an asynchronous subscription fanout notification payload (notifications.inbox@1).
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

// WorkDisclosure carries commercial promotion disclosure metadata (promotions.disclosures@1).
type WorkDisclosure = struct {
	ContainsCommercialPromotion bool
	DisclosureLabel             string
	BrandDealID                 string
	BrandName                   string
	Locked                      bool
}

// PromotionRequest carries feed context for selecting promoted slots (promotions.feed-injector@1).
type PromotionRequest = struct {
	Surface         string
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

// PromotedSlot carries one native promoted card injected into a feed (promotions.feed-injector@1).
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
	Badge           string
	DisclosureText  string
	ImpressionToken string
}

// SettlementLeg carries one recipient share in a multi-party commerce settlement (commerce.settlement@1).
type SettlementLeg = struct {
	RecipientAccountID string
	Role               string
	AmountCents        int64
}

// ChargeBuyerInput requests a direct commerce buyer charge (commerce.settlement@1).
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

// SettlementResult summarizes one commerce charge or escrow transition (commerce.settlement@1).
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

// EscrowFreezeInput requests a commerce wallet escrow hold (commerce.settlement@1).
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

// EscrowReleaseInput requests releasing held commerce escrow funds (commerce.settlement@1).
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

// EscrowRefundInput requests refunding held commerce escrow funds (commerce.settlement@1).
type EscrowRefundInput = struct {
	EscrowID       string
	AmountCents    int64
	IdempotencyKey string
	Now            int64
}

// CoinTransferInput requests a credit or debit in the virtual coin ledger (growth.coins@1).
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

// CoinTransferResult summarizes one virtual coin transfer (growth.coins@1).
type CoinTransferResult = struct {
	EntryID      string
	TxID         string
	BalanceAfter int64
	Idempotent   bool
}

// CoinBalance describes an account's virtual coin ledger balance (growth.coins@1).
type CoinBalance = struct {
	AccountID     string
	Balance       int64
	TotalCredited int64
	TotalDebited  int64
	Version       int64
	UpdatedAt     int64
}
