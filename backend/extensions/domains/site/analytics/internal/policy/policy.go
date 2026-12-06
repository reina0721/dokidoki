// Package policy defines dynamic runtime configuration defaults, schema, and loader
// for the "analytics" runtimecfg namespace.
package policy

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "analytics"

	minRollupIntervalMinutes = 5
	maxRollupIntervalMinutes = 1440
	minRawEventRetentionDays = 7
	maxRawEventRetentionDays = 365
	minQueryRangeDays        = 1
	maxQueryRangeDaysBound   = 730
	minModerationSLASeconds  = 60
	maxModerationSLASeconds  = 86400
	minCacheTTLSeconds       = 0
	maxCacheTTLSeconds       = 3600
)

// Config holds hot-reloadable operational settings for the site-wide BI aggregation engine.
type Config struct {
	Enabled                    bool
	RollupIntervalMinutes      int
	RawEventRetentionDays      int
	MaxQueryRangeDays          int
	ModerationSLATargetSeconds int
	CacheTTLSeconds            int
}

// DefaultConfig returns safe built-in defaults for site-wide BI rollups and queries.
func DefaultConfig() Config {
	return Config{
		Enabled:                    true,
		RollupIntervalMinutes:      30,
		RawEventRetentionDays:      35,
		MaxQueryRangeDays:          180,
		ModerationSLATargetSeconds: 1800,
		CacheTTLSeconds:            120,
	}
}

// Load overlays the persisted "analytics" runtimecfg namespace onto defaults.
func Load(ctx context.Context, reader runtimecfg.Reader) Config {
	def := DefaultConfig()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded, def)
}

func normalize(cfg, def Config) Config {
	if cfg.RollupIntervalMinutes < minRollupIntervalMinutes || cfg.RollupIntervalMinutes > maxRollupIntervalMinutes {
		cfg.RollupIntervalMinutes = def.RollupIntervalMinutes
	}
	if cfg.RawEventRetentionDays < minRawEventRetentionDays || cfg.RawEventRetentionDays > maxRawEventRetentionDays {
		cfg.RawEventRetentionDays = def.RawEventRetentionDays
	}
	if cfg.MaxQueryRangeDays < minQueryRangeDays || cfg.MaxQueryRangeDays > maxQueryRangeDaysBound {
		cfg.MaxQueryRangeDays = def.MaxQueryRangeDays
	}
	if cfg.ModerationSLATargetSeconds < minModerationSLASeconds || cfg.ModerationSLATargetSeconds > maxModerationSLASeconds {
		cfg.ModerationSLATargetSeconds = def.ModerationSLATargetSeconds
	}
	if cfg.CacheTTLSeconds < minCacheTTLSeconds || cfg.CacheTTLSeconds > maxCacheTTLSeconds {
		cfg.CacheTTLSeconds = def.CacheTTLSeconds
	}
	return cfg
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "analytics".
func SchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultConfig()
	minInt, maxInt := float64(minRollupIntervalMinutes), float64(maxRollupIntervalMinutes)
	minRet, maxRet := float64(minRawEventRetentionDays), float64(maxRawEventRetentionDays)
	minRng, maxRng := float64(minQueryRangeDays), float64(maxQueryRangeDaysBound)
	minSLA, maxSLA := float64(minModerationSLASeconds), float64(maxModerationSLASeconds)
	minTTL, maxTTL := float64(minCacheTTLSeconds), float64(maxCacheTTLSeconds)
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.analytics",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        def.Enabled,
				HotReload:      true,
				DescriptionKey: "analytics.config.enabled",
			},
			{
				Key:            "rollupIntervalMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        def.RollupIntervalMinutes,
				Min:            &minInt,
				Max:            &maxInt,
				HotReload:      true,
				DescriptionKey: "analytics.config.rollup_interval_minutes",
			},
			{
				Key:            "rawEventRetentionDays",
				Type:           runtimecfg.TypeInt,
				Default:        def.RawEventRetentionDays,
				Min:            &minRet,
				Max:            &maxRet,
				HotReload:      true,
				DescriptionKey: "analytics.config.raw_event_retention_days",
			},
			{
				Key:            "maxQueryRangeDays",
				Type:           runtimecfg.TypeInt,
				Default:        def.MaxQueryRangeDays,
				Min:            &minRng,
				Max:            &maxRng,
				HotReload:      true,
				DescriptionKey: "analytics.config.max_query_range_days",
			},
			{
				Key:            "moderationSlaTargetSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        def.ModerationSLATargetSeconds,
				Min:            &minSLA,
				Max:            &maxSLA,
				HotReload:      true,
				DescriptionKey: "analytics.config.moderation_sla_target_seconds",
			},
			{
				Key:            "cacheTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        def.CacheTTLSeconds,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "analytics.config.cache_ttl_seconds",
			},
		},
	}
}
