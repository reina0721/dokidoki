// Package config declares the dynamic runtimecfg schema for namespace "openplatform"
// and loads normalized webhook, bot, and syndication feed limits.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "openplatform"

	DefaultWebhooksEnabled       = true
	DefaultMaxWebhooksPerCreator = 10
	DefaultMaxWebhooksPerCircle  = 10
	DefaultWebhookMaxRetries     = 5
	DefaultWebhookTimeoutMs      = 5000
	DefaultBotsEnabled           = true
	DefaultFeedsEnabled          = true
	DefaultFeedMaxItems          = 50
	DefaultFeedSiteBaseURL       = "https://dokidoki.example"

	MinWebhooksCap    = 1
	MaxWebhooksCap    = 100
	MaxRetriesCap     = 10
	MinTimeoutMs      = 500
	MaxTimeoutMs      = 30000
	MinFeedMaxItems   = 1
	MaxFeedMaxItems   = 200
)

// Settings holds effective dynamic settings for domains.openplatform.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	WebhooksEnabled       bool
	MaxWebhooksPerCreator int
	MaxWebhooksPerCircle  int
	WebhookMaxRetries     int
	WebhookTimeoutMs      int
	BotsEnabled           bool
	FeedsEnabled          bool
	FeedMaxItems          int
	FeedSiteBaseUrl       string
}

// Defaults returns baseline openplatform configuration when no override exists.
func Defaults() Settings {
	return Settings{
		WebhooksEnabled:       DefaultWebhooksEnabled,
		MaxWebhooksPerCreator: DefaultMaxWebhooksPerCreator,
		MaxWebhooksPerCircle:  DefaultMaxWebhooksPerCircle,
		WebhookMaxRetries:     DefaultWebhookMaxRetries,
		WebhookTimeoutMs:      DefaultWebhookTimeoutMs,
		BotsEnabled:           DefaultBotsEnabled,
		FeedsEnabled:          DefaultFeedsEnabled,
		FeedMaxItems:          DefaultFeedMaxItems,
		FeedSiteBaseUrl:       DefaultFeedSiteBaseURL,
	}
}

// Load reads namespace "openplatform" from reader and normalizes values to safe bounds.
func Load(ctx context.Context, reader runtimecfg.Reader) Settings {
	def := Defaults()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded)
}

func normalize(s Settings) Settings {
	def := Defaults()
	if s.MaxWebhooksPerCreator < MinWebhooksCap {
		s.MaxWebhooksPerCreator = def.MaxWebhooksPerCreator
	}
	if s.MaxWebhooksPerCreator > MaxWebhooksCap {
		s.MaxWebhooksPerCreator = MaxWebhooksCap
	}
	if s.MaxWebhooksPerCircle < MinWebhooksCap {
		s.MaxWebhooksPerCircle = def.MaxWebhooksPerCircle
	}
	if s.MaxWebhooksPerCircle > MaxWebhooksCap {
		s.MaxWebhooksPerCircle = MaxWebhooksCap
	}
	if s.WebhookMaxRetries < 0 {
		s.WebhookMaxRetries = 0
	}
	if s.WebhookMaxRetries > MaxRetriesCap {
		s.WebhookMaxRetries = MaxRetriesCap
	}
	if s.WebhookTimeoutMs < MinTimeoutMs {
		s.WebhookTimeoutMs = def.WebhookTimeoutMs
	}
	if s.WebhookTimeoutMs > MaxTimeoutMs {
		s.WebhookTimeoutMs = MaxTimeoutMs
	}
	if s.FeedMaxItems < MinFeedMaxItems {
		s.FeedMaxItems = def.FeedMaxItems
	}
	if s.FeedMaxItems > MaxFeedMaxItems {
		s.FeedMaxItems = MaxFeedMaxItems
	}
	base := strings.TrimRight(strings.TrimSpace(s.FeedSiteBaseUrl), "/")
	if base == "" {
		base = def.FeedSiteBaseUrl
	}
	s.FeedSiteBaseUrl = base
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "openplatform".
func SchemaSpec() runtimecfg.SchemaSpec {
	minHooks := float64(MinWebhooksCap)
	maxHooks := float64(MaxWebhooksCap)
	minZero := 0.0
	maxRetries := float64(MaxRetriesCap)
	minTimeout := float64(MinTimeoutMs)
	maxTimeout := float64(MaxTimeoutMs)
	minFeed := float64(MinFeedMaxItems)
	maxFeed := float64(MaxFeedMaxItems)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.openplatform",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "webhooksEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultWebhooksEnabled,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_webhooks_enabled",
			},
			{
				Key:            "maxWebhooksPerCreator",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxWebhooksPerCreator,
				Min:            &minHooks,
				Max:            &maxHooks,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_max_webhooks_per_creator",
			},
			{
				Key:            "maxWebhooksPerCircle",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxWebhooksPerCircle,
				Min:            &minHooks,
				Max:            &maxHooks,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_max_webhooks_per_circle",
			},
			{
				Key:            "webhookMaxRetries",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultWebhookMaxRetries,
				Min:            &minZero,
				Max:            &maxRetries,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_webhook_max_retries",
			},
			{
				Key:            "webhookTimeoutMs",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultWebhookTimeoutMs,
				Min:            &minTimeout,
				Max:            &maxTimeout,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_webhook_timeout_ms",
			},
			{
				Key:            "botsEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultBotsEnabled,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_bots_enabled",
			},
			{
				Key:            "feedsEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultFeedsEnabled,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_feeds_enabled",
			},
			{
				Key:            "feedMaxItems",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFeedMaxItems,
				Min:            &minFeed,
				Max:            &maxFeed,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_feed_max_items",
			},
			{
				Key:            "feedSiteBaseUrl",
				Type:           runtimecfg.TypeString,
				Default:        DefaultFeedSiteBaseURL,
				HotReload:      true,
				DescriptionKey: "openplatform.cfg_feed_site_base_url",
			},
		},
	}
}
