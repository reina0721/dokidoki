// Package config declares the dynamic runtimecfg schema for namespace "topics"
// and loads normalized site-wide defaults for topic tagging, governance, and hot ranking.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hashtag"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/topics/internal/hotscore"
)

const (
	Namespace = "topics"

	MinTopicsPerWork       = 1
	MaxTopicsPerWork       = 20
	MinHostsPerTopic       = 1
	MaxHostsPerTopic       = 50
	MinPinnedWorksPerTopic = 1
	MaxPinnedWorksPerTopic = 50
	MinTimelineEvents      = 10
	MaxTimelineEvents      = 1000
	MinTrendingCacheTTL    = 5
	MaxTrendingCacheTTL    = 3600
)

// Settings holds the effective dynamic configuration for domains.topics.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	HotGravity                float64
	MaxTopicsPerWork          int
	MaxHostsPerTopic          int
	MaxPinnedWorksPerTopic    int
	MaxTimelineEventsPerTopic int
	TrendingCacheTTLSeconds   int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		HotGravity:                hotscore.DefaultGravity,
		MaxTopicsPerWork:          hashtag.DefaultMaxTopicsLimit,
		MaxHostsPerTopic:          10,
		MaxPinnedWorksPerTopic:    10,
		MaxTimelineEventsPerTopic: 200,
		TrendingCacheTTLSeconds:   60,
	}
}

// Load reads namespace "topics" from reader, falling back to normalized defaults on absence.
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
	s.HotGravity = hotscore.ClampGravity(s.HotGravity)
	if s.MaxTopicsPerWork < MinTopicsPerWork {
		s.MaxTopicsPerWork = def.MaxTopicsPerWork
	}
	if s.MaxTopicsPerWork > MaxTopicsPerWork {
		s.MaxTopicsPerWork = MaxTopicsPerWork
	}
	if s.MaxHostsPerTopic < MinHostsPerTopic {
		s.MaxHostsPerTopic = def.MaxHostsPerTopic
	}
	if s.MaxHostsPerTopic > MaxHostsPerTopic {
		s.MaxHostsPerTopic = MaxHostsPerTopic
	}
	if s.MaxPinnedWorksPerTopic < MinPinnedWorksPerTopic {
		s.MaxPinnedWorksPerTopic = def.MaxPinnedWorksPerTopic
	}
	if s.MaxPinnedWorksPerTopic > MaxPinnedWorksPerTopic {
		s.MaxPinnedWorksPerTopic = MaxPinnedWorksPerTopic
	}
	if s.MaxTimelineEventsPerTopic < MinTimelineEvents {
		s.MaxTimelineEventsPerTopic = def.MaxTimelineEventsPerTopic
	}
	if s.MaxTimelineEventsPerTopic > MaxTimelineEvents {
		s.MaxTimelineEventsPerTopic = MaxTimelineEvents
	}
	if s.TrendingCacheTTLSeconds < MinTrendingCacheTTL {
		s.TrendingCacheTTLSeconds = def.TrendingCacheTTLSeconds
	}
	if s.TrendingCacheTTLSeconds > MaxTrendingCacheTTL {
		s.TrendingCacheTTLSeconds = MaxTrendingCacheTTL
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "topics".
func SchemaSpec() runtimecfg.SchemaSpec {
	minGravity := hotscore.MinGravity
	maxGravity := hotscore.MaxGravity
	minTopics := float64(MinTopicsPerWork)
	maxTopics := float64(MaxTopicsPerWork)
	minHosts := float64(MinHostsPerTopic)
	maxHosts := float64(MaxHostsPerTopic)
	minPinned := float64(MinPinnedWorksPerTopic)
	maxPinned := float64(MaxPinnedWorksPerTopic)
	minEvents := float64(MinTimelineEvents)
	maxEvents := float64(MaxTimelineEvents)
	minTTL := float64(MinTrendingCacheTTL)
	maxTTL := float64(MaxTrendingCacheTTL)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.topics",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "hotGravity",
				Type:           runtimecfg.TypeFloat,
				Default:        hotscore.DefaultGravity,
				Min:            &minGravity,
				Max:            &maxGravity,
				HotReload:      true,
				DescriptionKey: "topics.cfg_hot_gravity",
			},
			{
				Key:            "maxTopicsPerWork",
				Type:           runtimecfg.TypeInt,
				Default:        hashtag.DefaultMaxTopicsLimit,
				Min:            &minTopics,
				Max:            &maxTopics,
				HotReload:      true,
				DescriptionKey: "topics.cfg_max_topics_per_work",
			},
			{
				Key:            "maxHostsPerTopic",
				Type:           runtimecfg.TypeInt,
				Default:        10,
				Min:            &minHosts,
				Max:            &maxHosts,
				HotReload:      true,
				DescriptionKey: "topics.cfg_max_hosts_per_topic",
			},
			{
				Key:            "maxPinnedWorksPerTopic",
				Type:           runtimecfg.TypeInt,
				Default:        10,
				Min:            &minPinned,
				Max:            &maxPinned,
				HotReload:      true,
				DescriptionKey: "topics.cfg_max_pinned_works_per_topic",
			},
			{
				Key:            "maxTimelineEventsPerTopic",
				Type:           runtimecfg.TypeInt,
				Default:        200,
				Min:            &minEvents,
				Max:            &maxEvents,
				HotReload:      true,
				DescriptionKey: "topics.cfg_max_timeline_events_per_topic",
			},
			{
				Key:            "trendingCacheTtlSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        60,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "topics.cfg_trending_cache_ttl_seconds",
			},
		},
	}
}
