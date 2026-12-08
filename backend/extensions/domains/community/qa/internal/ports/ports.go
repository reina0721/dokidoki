// Package ports declares narrow cross-leaf Go interfaces and unnamed struct
// aliases consumed by domains.qa without importing sibling extension packages.
package ports

import "context"

// EscrowHoldInput structurally matches growth.escrow@1.
type EscrowHoldInput = struct {
	EscrowID       string
	PayerAccountID string
	Amount         int64
	Reason         string
	RefKind        string
	RefID          string
	IdempotencyKey string
	Now            int64
}

// EscrowPayout structurally matches growth.escrow@1.
type EscrowPayout = struct {
	RecipientAccountID string
	Amount             int64
}

// EscrowSettleInput structurally matches growth.escrow@1.
type EscrowSettleInput = struct {
	EscrowID       string
	Payouts        []EscrowPayout
	IdempotencyKey string
	Now            int64
}

// EscrowRefundInput structurally matches growth.escrow@1.
type EscrowRefundInput = struct {
	EscrowID       string
	IdempotencyKey string
	Now            int64
}

// EscrowRecord structurally matches growth.escrow@1.
type EscrowRecord = struct {
	Payouts              []EscrowPayout
	SettleIdempotencyKey string
	EscrowID             string
	PayerAccountID       string
	Amount               int64
	Reason               string
	RefKind              string
	RefID                string
	Status               string
	CreatedAt            int64
	SettledAt            int64
	Idempotent           bool
}

// CoinEscrow structurally matches growth.escrow@1.0.0.
type CoinEscrow interface {
	ListEscrows(ctx context.Context, reason, refKind, afterID string, createdBefore int64, limit int) ([]EscrowRecord, error)
	Hold(ctx context.Context, in EscrowHoldInput) (EscrowRecord, error)
	Settle(ctx context.Context, in EscrowSettleInput) (EscrowRecord, error)
	Refund(ctx context.Context, in EscrowRefundInput) (EscrowRecord, error)
	GetEscrow(ctx context.Context, escrowID string) (EscrowRecord, bool, error)
}

// NoticeEvent structurally matches notifications.inbox@1.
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

// FanoutEvent structurally matches notifications.inbox@1.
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

// NotificationInbox structurally matches notifications.inbox@1.
type NotificationInbox interface {
	Notify(ctx context.Context, ev NoticeEvent) error
	EnqueueFanout(ctx context.Context, ev FanoutEvent) error
}

// TopicRef structurally matches topics.ensure@1.
type TopicRef = struct {
	TopicID        string
	Name           string
	NormalizedName string
	Created        bool
}

// TopicEnsureResult structurally matches topics.ensure@1.
type TopicEnsureResult = struct {
	Topics      []TopicRef
	LinkedCount int
}

// TopicEnsurer structurally matches topics.ensure@1.
type TopicEnsurer interface {
	EnsureTopics(ctx context.Context, rawNames []string, creatorAccountID string, creatorUID int64) (TopicEnsureResult, error)
	ExtractAndEnsure(ctx context.Context, text string, creatorAccountID string, creatorUID int64) (TopicEnsureResult, error)
	EnsureAndLinkWork(ctx context.Context, rawNames []string, workKind, workID, authorAccountID string, authorUID int64, engagement int64, publishedAt int64) (TopicEnsureResult, error)
}

// ResolvedTagCard structurally matches tags.resolve@1.
type ResolvedTagCard = struct {
	TagID           int64
	CanonicalTagID  int64
	DefaultLocale   string
	DisplayName     string
	MergedIntoTagID int64
	Locked          bool
}

// TagResolver structurally matches tags.resolve@1.
type TagResolver interface {
	CanonicalizeIDs(ctx context.Context, ids []int64) ([]int64, error)
	ExpandQueryIDs(ctx context.Context, ids []int64, includeChildren bool) ([]int64, error)
	BatchCardsLocalized(ctx context.Context, ids []int64, locales []string) (map[int64]ResolvedTagCard, error)
}

// AccountSummary structurally matches accounts.directory@1.
type AccountSummary = struct {
	AccountID string
	UID       int64
	Email     string
	Roles     []string
	CreatedAt int64
}

// AccountDirectory structurally matches accounts.directory@1.
type AccountDirectory interface {
	ByAccountID(ctx context.Context, accountID string) (AccountSummary, bool, error)
	ByUID(ctx context.Context, uid int64) (AccountSummary, bool, error)
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]AccountSummary, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]AccountSummary, error)
}

// ProfileCard structurally matches profiles.cards@1.
type ProfileCard = struct {
	AccountID string
	UID       int64
	Username  string
	Nickname  string
	Avatar    string
	Signature string
	Gender    string
}

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// InteractionPrivacy structurally matches profiles.interaction-privacy@1.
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

// InteractionPrivacyReader structurally matches profiles.interaction-privacy@1.
type InteractionPrivacyReader interface {
	InteractionPrivacy(ctx context.Context, accountID string) (InteractionPrivacy, error)
}

// Following structurally matches relationships.following@1.
type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}

// MutualChecker structurally matches relationships.mutual@1.
type MutualChecker interface {
	IsMutual(context.Context, string, string) (bool, error)
}

// BlockingRelations structurally matches blocking.relations@1.
type BlockingRelations interface {
	BlockRelations(context.Context, string, string, int64) (bool, bool, bool, error)
}

// BlockRuleSet structurally matches blocking.content-policy@1.
type BlockRuleSet = struct {
	Viewer      string
	Authors     []*string
	Tags        []float64
	Keywords    []string
	Expressions []*string
}

// ContentPolicy structurally matches blocking.content-policy@1.
type ContentPolicy interface {
	ForAccount(context.Context, string) (BlockRuleSet, error)
	TextFilter(context.Context, string) (func(string) bool, error)
}

// DirectUploadGrant structurally matches assets.purpose-upload@1.
type DirectUploadGrant = struct {
	AssetKey  string
	UploadURL string
	Method    string
	Headers   map[string]string
	ExpiresAt int64
}

// PurposeUploadSigner structurally matches assets.purpose-upload@1.
type PurposeUploadSigner interface {
	SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (DirectUploadGrant, error)
}

// AssetReferences structurally matches assets.references@1.
type AssetReferences interface {
	Attach(ctx context.Context, owner, purpose, entity, slot, name string) error
	Mark(ctx context.Context, entity, stage string) error
	Detach(ctx context.Context, owner, purpose, entity, slot string) error
}
