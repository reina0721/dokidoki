// Package api defines vendor-neutral domain models, errors, and narrow ports
// for Webhooks, Official Bots, and Standard Syndication Feeds (domains.openplatform).
package api

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/domain"
	"time"
)

const (
	OwnerCreator = "creator"
	OwnerCircle  = "circle"

	DeliveryStatusPending   = "pending"
	DeliveryStatusRetrying  = "retrying"
	DeliveryStatusSucceeded = "succeeded"
	DeliveryStatusFailed    = "failed"

	FeedScopeUser      = "user"
	FeedScopeAnthology = "anthology"
	FeedScopeCircle    = "circle"
	FeedScopeTag       = "tag"

	FeedFormatRSS  = "rss"
	FeedFormatAtom = "atom"
	FeedFormatJSON = "json"
)

var (
	ErrNotFound           = errors.New("openplatform resource not found")
	ErrDuplicate          = errors.New("openplatform resource already exists")
	ErrLimitReached       = errors.New("webhook limit reached")
	ErrFeatureDisabled    = errors.New("openplatform feature disabled")
	ErrUnsupportedFormat  = errors.New("unsupported syndication feed format")
	ErrUnsupportedCommand = errors.New("unsupported bot slash command")
	ErrBotInactive        = errors.New("bot is inactive")
	ErrInvalidWebhookURL  = errors.New("webhook target url must use public https")
)

// CircleAuthority verifies current administrative membership in an active circle.
type CircleAuthority interface {
	CheckCircleAdmin(ctx context.Context, circleID, accountID string) (active, admin bool, err error)
}

// WebhookRecord represents one creator or circle webhook subscription.
// SigningSecret is returned once on creation and never exposed on subsequent reads.
type WebhookRecord struct {
	WebhookID        string
	OwnerType        string
	OwnerID          string
	CreatorAccountID string
	Name             string
	TargetURL        string
	Events           []string
	SigningSecret    string
	Enabled          bool
	CreatedAt        int64
	UpdatedAt        int64
}

// CreateWebhookInput holds validated attributes for creating a webhook.
type CreateWebhookInput struct {
	OwnerType        string
	OwnerID          string
	CreatorAccountID string
	Name             string
	TargetURL        string
	Events           []string
	SigningSecret    string
	Enabled          bool
	MaxAllowed       int
	Now              int64
}

// UpdateWebhookInput holds optional mutable fields for patching a webhook.
type UpdateWebhookInput struct {
	Name      *string
	TargetURL *string
	Events    []string
	HasEvents bool
	Enabled   *bool
	Now       int64
}

// WebhookDelivery represents one persisted outbound webhook delivery record.
type WebhookDelivery struct {
	DeliveryID  string
	WebhookID   string
	Event       string
	Payload     []byte
	Status      string
	Attempts    int
	StatusCode  int
	LatencyMs   int64
	OutcomeCode string
	NextRetryAt *int64
	DeliveredAt *int64
	CreatedAt   int64
	UpdatedAt   int64
}

// BotRecord represents an official bot registered by platform operators.
type BotRecord struct {
	BotID           string
	Handle          string
	Name            string
	Summary         string
	CallbackURL     string
	SigningSecret   string
	AllowedCommands []string
	Active          bool
	CreatedBy       string
	CreatedAt       int64
	UpdatedAt       int64
}

// CreateBotInput holds validated attributes for registering an official bot.
type CreateBotInput struct {
	Handle          string
	Name            string
	Summary         string
	CallbackURL     string
	SigningSecret   string
	AllowedCommands []string
	Active          bool
	CreatedBy       string
	Now             int64
}

// UpdateBotInput holds optional fields for updating an official bot.
type UpdateBotInput struct {
	Name            *string
	Summary         *string
	CallbackURL     *string
	SigningSecret   *string
	AllowedCommands []string
	HasCommands     bool
	Active          *bool
	Now             int64
}

// AdminListWebhooksQuery filters platform-wide outbound webhook inspections.
type AdminListWebhooksQuery struct {
	OwnerType string
	Enabled   *bool
	Query     string
	Page      int
	PageSize  int
}

// AdminListFeedItemsQuery filters manually seeded syndication items.
type AdminListFeedItemsQuery struct {
	Scope    string
	ScopeRef string
	Query    string
	Page     int
	PageSize int
}

// BotCommandInvocation captures one slash-command execution log.
type BotCommandInvocation struct {
	InvocationID   string
	BotID          string
	BotHandle      string
	ActorAccountID string
	ActorUID       int64
	Command        string
	Args           string
	ContextType    string
	ContextID      string
	Status         string
	StatusCode     int
	OutputText     string
	LatencyMs      int64
	CreatedAt      int64
}

// InvokeBotCommandInput holds user input for executing a registered slash command.
type InvokeBotCommandInput struct {
	BotID          string
	ActorAccountID string
	ActorUID       int64
	Command        string
	Args           string
	ContextType    string
	ContextID      string
}

// SyndicationRecord represents a persisted syndication feed entry.
type SyndicationRecord struct {
	ItemID      string
	Scope       string
	ScopeRef    string
	Title       string
	Summary     string
	ContentHTML string
	LinkPath    string
	AuthorName  string
	VideoRef    string
	PublishedAt int64
	UpdatedAt   int64
}

// RenderedFeed holds serialized RSS/Atom/JSON Feed bytes and caching headers.
type RenderedFeed struct {
	Body        []byte
	ContentType string
	ETag        string
}

// ExportBundle aggregates account-owned openplatform records for data export.
type ExportBundle struct {
	Webhooks    []WebhookRecord
	Invocations []BotCommandInvocation
}

// VideoCard structurally matches videos.cards@1 via unnamed struct alias.
type VideoCard = domain.VideoCard

// VideoCards structurally matches videos.cards@1.
type VideoCards interface {
	BatchByRefs(ctx context.Context, refs []string) (map[string]VideoCard, error)
}

// ProfileCard structurally matches profiles.cards@1 via unnamed struct alias.
type ProfileCard = domain.ProfileCard

// ProfileCards structurally matches profiles.cards@1.
type ProfileCards interface {
	BatchByAccountIDs(ctx context.Context, accountIDs []string) (map[string]ProfileCard, error)
	BatchByUIDs(ctx context.Context, uids []int64) (map[int64]ProfileCard, error)
}

// HTTPPoster is a transport-free outbound HTTPS POST callback adapted in the root package
// from outboundhttp.safe-client@1.
type HTTPPoster func(ctx context.Context, targetURL string, headers map[string]string, body []byte, timeout time.Duration) (statusCode int, respSnippet string, err error)

// Store defines persistence operations owned by domains.openplatform.
type Store interface {
	CreateWebhook(ctx context.Context, in CreateWebhookInput) (WebhookRecord, error)
	ListWebhooks(ctx context.Context, ownerType, ownerID string) ([]WebhookRecord, error)
	ListAdminWebhooks(ctx context.Context, q AdminListWebhooksQuery) ([]WebhookRecord, int64, error)
	GetWebhook(ctx context.Context, webhookID string) (WebhookRecord, bool, error)
	UpdateWebhook(ctx context.Context, webhookID, ownerType, ownerID string, in UpdateWebhookInput) (WebhookRecord, error)
	AdminUpdateWebhookEnabled(ctx context.Context, webhookID string, enabled bool, now int64) (WebhookRecord, error)
	DeleteWebhook(ctx context.Context, webhookID, ownerType, ownerID string) error
	CreateDelivery(ctx context.Context, d WebhookDelivery) (WebhookDelivery, error)
	GetDelivery(ctx context.Context, deliveryID string) (WebhookDelivery, bool, error)
	UpdateDeliveryAttempt(ctx context.Context, deliveryID string, status string, attempts int, statusCode int, latencyMs int64, outcomeCode string, nextRetryAt, deliveredAt *int64, now int64) error
	ListDeliveries(ctx context.Context, webhookID string, limit int) ([]WebhookDelivery, error)

	CreateBot(ctx context.Context, in CreateBotInput) (BotRecord, error)
	ListBots(ctx context.Context, activeOnly bool) ([]BotRecord, error)
	GetBot(ctx context.Context, botID string) (BotRecord, bool, error)
	UpdateBot(ctx context.Context, botID string, in UpdateBotInput) (BotRecord, error)
	DeleteBot(ctx context.Context, botID string) error
	RecordBotInvocation(ctx context.Context, inv BotCommandInvocation) (BotCommandInvocation, error)

	UpsertSyndicationItem(ctx context.Context, rec SyndicationRecord) (SyndicationRecord, error)
	ListSyndicationItems(ctx context.Context, scope, scopeRef string, limit int) ([]SyndicationRecord, error)
	ListAdminSyndicationItems(ctx context.Context, q AdminListFeedItemsQuery) ([]SyndicationRecord, int64, error)
	DeleteSyndicationItem(ctx context.Context, itemID string) error

	ExportAccountData(ctx context.Context, accountID string) (ExportBundle, error)
	CleanupAccountData(ctx context.Context, accountID string) error
}

// Dispatcher handles signed webhook delivery, exponential backoff retries,
// official bot slash-command invocation, and RSS/Atom/JSON Feed rendering.
type Dispatcher interface {
	DispatchEvent(ctx context.Context, ownerType, ownerID, event string, payload []byte) ([]WebhookDelivery, error)
	TriggerPing(ctx context.Context, webhook WebhookRecord) (WebhookDelivery, error)
	DeliverAttempt(ctx context.Context, deliveryID string) error
	InvokeBotCommand(ctx context.Context, in InvokeBotCommandInput) (BotCommandInvocation, error)
	RenderFeed(ctx context.Context, scope, ref, format string) (RenderedFeed, error)
}
