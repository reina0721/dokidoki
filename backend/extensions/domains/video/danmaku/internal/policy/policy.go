// Package policy defines dynamic runtime configuration defaults, schema, and loader
// for the "danmaku" runtimecfg namespace.
package policy

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "danmaku"

// Config holds hot-reloadable thresholds and pool quotas for danmaku operations.
type Config struct {
	HighUpvoteThreshold            int
	AdvancedScriptQuotaPerVideo    int
	AdvancedScriptQuotaPerUser     int
	ProtectedSubtitleQuotaPerVideo int
	StandardPoolLimitPerPart       int
	AdvancedScriptAllowedRoles     []string
}

// DefaultConfig returns safe built-in defaults when no runtimecfg overrides exist.
func DefaultConfig() Config {
	return Config{
		HighUpvoteThreshold:            10,
		AdvancedScriptQuotaPerVideo:    100,
		AdvancedScriptQuotaPerUser:     20,
		ProtectedSubtitleQuotaPerVideo: 500,
		StandardPoolLimitPerPart:       5000,
		AdvancedScriptAllowedRoles:     []string{"creator_verified", "danmaku_scripter", "admin"},
	}
}

// Load overlays the persisted "danmaku" runtimecfg namespace onto defaults.
func Load(ctx context.Context, reader runtimecfg.Reader) Config {
	def := DefaultConfig()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded, def)
}

func normalize(cfg, def Config) Config {
	if cfg.HighUpvoteThreshold < 1 {
		cfg.HighUpvoteThreshold = def.HighUpvoteThreshold
	}
	if cfg.AdvancedScriptQuotaPerVideo < 0 {
		cfg.AdvancedScriptQuotaPerVideo = def.AdvancedScriptQuotaPerVideo
	}
	if cfg.AdvancedScriptQuotaPerUser < 0 {
		cfg.AdvancedScriptQuotaPerUser = def.AdvancedScriptQuotaPerUser
	}
	if cfg.ProtectedSubtitleQuotaPerVideo < 0 {
		cfg.ProtectedSubtitleQuotaPerVideo = def.ProtectedSubtitleQuotaPerVideo
	}
	if cfg.StandardPoolLimitPerPart < 100 {
		cfg.StandardPoolLimitPerPart = def.StandardPoolLimitPerPart
	}
	cleaned := make([]string, 0, len(cfg.AdvancedScriptAllowedRoles))
	for _, role := range cfg.AdvancedScriptAllowedRoles {
		if r := strings.TrimSpace(role); r != "" {
			cleaned = append(cleaned, r)
		}
	}
	cfg.AdvancedScriptAllowedRoles = cleaned
	return cfg
}

// HasAllowedRole reports whether any role in accountRoles matches cfg.AdvancedScriptAllowedRoles.
func (c Config) HasAllowedRole(accountRoles []string) bool {
	if len(c.AdvancedScriptAllowedRoles) == 0 || len(accountRoles) == 0 {
		return false
	}
	for _, r := range accountRoles {
		trimmed := strings.TrimSpace(r)
		if trimmed == "" {
			continue
		}
		if slices.ContainsFunc(c.AdvancedScriptAllowedRoles, func(allowed string) bool {
			return strings.EqualFold(trimmed, allowed)
		}) {
			return true
		}
	}
	return false
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "danmaku".
func SchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultConfig()
	minZero := 0.0
	minOne := 1.0
	minStandard := 100.0
	maxThreshold := 100000.0
	maxVideoQuota := 10000.0
	maxUserQuota := 1000.0
	maxStandard := 100000.0
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.danmaku",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "highUpvoteThreshold",
				Type:           runtimecfg.TypeInt,
				Default:        def.HighUpvoteThreshold,
				Min:            &minOne,
				Max:            &maxThreshold,
				HotReload:      true,
				DescriptionKey: "danmaku.config.high_upvote_threshold",
			},
			{
				Key:            "advancedScriptQuotaPerVideo",
				Type:           runtimecfg.TypeInt,
				Default:        def.AdvancedScriptQuotaPerVideo,
				Min:            &minZero,
				Max:            &maxVideoQuota,
				HotReload:      true,
				DescriptionKey: "danmaku.config.advanced_script_quota_per_video",
			},
			{
				Key:            "advancedScriptQuotaPerUser",
				Type:           runtimecfg.TypeInt,
				Default:        def.AdvancedScriptQuotaPerUser,
				Min:            &minZero,
				Max:            &maxUserQuota,
				HotReload:      true,
				DescriptionKey: "danmaku.config.advanced_script_quota_per_user",
			},
			{
				Key:            "protectedSubtitleQuotaPerVideo",
				Type:           runtimecfg.TypeInt,
				Default:        def.ProtectedSubtitleQuotaPerVideo,
				Min:            &minZero,
				Max:            &maxVideoQuota,
				HotReload:      true,
				DescriptionKey: "danmaku.config.protected_subtitle_quota_per_video",
			},
			{
				Key:            "standardPoolLimitPerPart",
				Type:           runtimecfg.TypeInt,
				Default:        def.StandardPoolLimitPerPart,
				Min:            &minStandard,
				Max:            &maxStandard,
				HotReload:      true,
				DescriptionKey: "danmaku.config.standard_pool_limit_per_part",
			},
			{
				Key:            "advancedScriptAllowedRoles",
				Type:           runtimecfg.TypeStringList,
				Default:        slices.Clone(def.AdvancedScriptAllowedRoles),
				HotReload:      true,
				DescriptionKey: "danmaku.config.advanced_script_allowed_roles",
			},
		},
	}
}
