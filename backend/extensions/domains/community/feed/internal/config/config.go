// Package config declares the dynamic runtimecfg schema for namespace "feed"
// and loads normalized hybrid push/pull fanout and unread-counter settings.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "feed"

	DefaultCelebrityFollowerThreshold = 5000
	DefaultFanoutBatchSize            = 500
	DefaultMaxUnreadCount             = 999
	DefaultInboxRetentionDays         = 30

	MaxCelebrityFollowerThreshold = 10000000
	MaxFanoutBatchSize            = 5000
	MaxUnreadCountLimit           = 10000
	MaxInboxRetentionDays         = 365
)

// Settings holds the effective dynamic configuration for domains.feed.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	CelebrityFollowerThreshold int
	FanoutBatchSize            int
	MaxUnreadCount             int
	InboxRetentionDays         int
}

// Defaults returns the baseline feed settings used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		CelebrityFollowerThreshold: DefaultCelebrityFollowerThreshold,
		FanoutBatchSize:            DefaultFanoutBatchSize,
		MaxUnreadCount:             DefaultMaxUnreadCount,
		InboxRetentionDays:         DefaultInboxRetentionDays,
	}
}

// Load reads namespace "feed" from reader and normalizes out-of-range values to safe bounds.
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
	if s.CelebrityFollowerThreshold < 1 {
		s.CelebrityFollowerThreshold = def.CelebrityFollowerThreshold
	}
	if s.CelebrityFollowerThreshold > MaxCelebrityFollowerThreshold {
		s.CelebrityFollowerThreshold = MaxCelebrityFollowerThreshold
	}
	if s.FanoutBatchSize < 1 {
		s.FanoutBatchSize = def.FanoutBatchSize
	}
	if s.FanoutBatchSize > MaxFanoutBatchSize {
		s.FanoutBatchSize = MaxFanoutBatchSize
	}
	if s.MaxUnreadCount < 1 {
		s.MaxUnreadCount = def.MaxUnreadCount
	}
	if s.MaxUnreadCount > MaxUnreadCountLimit {
		s.MaxUnreadCount = MaxUnreadCountLimit
	}
	if s.InboxRetentionDays < 1 {
		s.InboxRetentionDays = def.InboxRetentionDays
	}
	if s.InboxRetentionDays > MaxInboxRetentionDays {
		s.InboxRetentionDays = MaxInboxRetentionDays
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "feed".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	maxThreshold := float64(MaxCelebrityFollowerThreshold)
	maxBatch := float64(MaxFanoutBatchSize)
	maxUnread := float64(MaxUnreadCountLimit)
	maxRetention := float64(MaxInboxRetentionDays)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.feed",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "celebrityFollowerThreshold",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCelebrityFollowerThreshold,
				Min:            &minOne,
				Max:            &maxThreshold,
				HotReload:      true,
				DescriptionKey: "feed.cfg_celebrity_follower_threshold",
			},
			{
				Key:            "fanoutBatchSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultFanoutBatchSize,
				Min:            &minOne,
				Max:            &maxBatch,
				HotReload:      true,
				DescriptionKey: "feed.cfg_fanout_batch_size",
			},
			{
				Key:            "maxUnreadCount",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxUnreadCount,
				Min:            &minOne,
				Max:            &maxUnread,
				HotReload:      true,
				DescriptionKey: "feed.cfg_max_unread_count",
			},
			{
				Key:            "inboxRetentionDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultInboxRetentionDays,
				Min:            &minOne,
				Max:            &maxRetention,
				HotReload:      true,
				DescriptionKey: "feed.cfg_inbox_retention_days",
			},
		},
	}
}
