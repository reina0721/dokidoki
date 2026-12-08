// Package config declares the dynamic runtimecfg schema for namespace "qa"
// and loads normalized site-wide Q&A and bounty settings.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/qa/api"
)

const (
	Namespace = "qa"

	DefaultMinBountyCoins            = 1
	DefaultMaxBountyCoins            = 10000
	DefaultBountyTTLHours            = 168
	DefaultMaxBountyTTLHours         = 720
	DefaultMaxInvitationsPerQuestion = 10
	DefaultLowQualityDownvoteRatio   = 0.65
	DefaultLowQualityMinDownvotes    = 5
	DefaultMaxTagsPerQuestion        = 10

	hardMaxBountyCoins     = 100000
	hardMaxBountyTTLHours  = 2160
	hardMaxInvitations     = 100
	hardMaxMinDownvotes    = 1000
	hardMaxTagsPerQuestion = 30
	minDownvoteRatio       = 0.1
	maxDownvoteRatio       = 1.0
)

// Settings holds the effective dynamic configuration for domains.qa.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                   bool
	BountyEnabled             bool
	MinBountyCoins            int64
	MaxBountyCoins            int64
	DefaultBountyTTLHours     int
	MaxBountyTTLHours         int
	TimeoutZeroEligiblePolicy string
	MaxInvitationsPerQuestion int
	LowQualityDownvoteRatio   float64
	LowQualityMinDownvotes    int
	MaxTagsPerQuestion        int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		Enabled:                   true,
		BountyEnabled:             true,
		MinBountyCoins:            DefaultMinBountyCoins,
		MaxBountyCoins:            DefaultMaxBountyCoins,
		DefaultBountyTTLHours:     DefaultBountyTTLHours,
		MaxBountyTTLHours:         DefaultMaxBountyTTLHours,
		TimeoutZeroEligiblePolicy: api.ZeroEligibleRefund,
		MaxInvitationsPerQuestion: DefaultMaxInvitationsPerQuestion,
		LowQualityDownvoteRatio:   DefaultLowQualityDownvoteRatio,
		LowQualityMinDownvotes:    DefaultLowQualityMinDownvotes,
		MaxTagsPerQuestion:        DefaultMaxTagsPerQuestion,
	}
}

// Load reads namespace "qa" from reader, falling back to normalized defaults on absence.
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
	if s.MinBountyCoins < 1 {
		s.MinBountyCoins = def.MinBountyCoins
	}
	if s.MinBountyCoins > hardMaxBountyCoins {
		s.MinBountyCoins = hardMaxBountyCoins
	}
	if s.MaxBountyCoins < s.MinBountyCoins {
		s.MaxBountyCoins = max(def.MaxBountyCoins, s.MinBountyCoins)
	}
	if s.MaxBountyCoins > hardMaxBountyCoins {
		s.MaxBountyCoins = hardMaxBountyCoins
	}
	if s.MaxBountyTTLHours < 1 {
		s.MaxBountyTTLHours = def.MaxBountyTTLHours
	}
	if s.MaxBountyTTLHours > hardMaxBountyTTLHours {
		s.MaxBountyTTLHours = hardMaxBountyTTLHours
	}
	if s.DefaultBountyTTLHours < 1 {
		s.DefaultBountyTTLHours = def.DefaultBountyTTLHours
	}
	if s.DefaultBountyTTLHours > s.MaxBountyTTLHours {
		s.DefaultBountyTTLHours = s.MaxBountyTTLHours
	}
	switch strings.ToLower(strings.TrimSpace(s.TimeoutZeroEligiblePolicy)) {
	case api.ZeroEligibleRefund:
		s.TimeoutZeroEligiblePolicy = api.ZeroEligibleRefund
	case api.ZeroEligibleTreasury:
		s.TimeoutZeroEligiblePolicy = api.ZeroEligibleTreasury
	default:
		s.TimeoutZeroEligiblePolicy = def.TimeoutZeroEligiblePolicy
	}
	if s.MaxInvitationsPerQuestion < 1 {
		s.MaxInvitationsPerQuestion = def.MaxInvitationsPerQuestion
	}
	if s.MaxInvitationsPerQuestion > hardMaxInvitations {
		s.MaxInvitationsPerQuestion = hardMaxInvitations
	}
	if s.LowQualityDownvoteRatio < minDownvoteRatio || s.LowQualityDownvoteRatio > maxDownvoteRatio {
		s.LowQualityDownvoteRatio = def.LowQualityDownvoteRatio
	}
	if s.LowQualityMinDownvotes < 1 {
		s.LowQualityMinDownvotes = def.LowQualityMinDownvotes
	}
	if s.LowQualityMinDownvotes > hardMaxMinDownvotes {
		s.LowQualityMinDownvotes = hardMaxMinDownvotes
	}
	if s.MaxTagsPerQuestion < 1 {
		s.MaxTagsPerQuestion = def.MaxTagsPerQuestion
	}
	if s.MaxTagsPerQuestion > hardMaxTagsPerQuestion {
		s.MaxTagsPerQuestion = hardMaxTagsPerQuestion
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "qa".
func SchemaSpec() runtimecfg.SchemaSpec {
	minOne := 1.0
	maxBounty := float64(hardMaxBountyCoins)
	maxTTL := float64(hardMaxBountyTTLHours)
	maxInvites := float64(hardMaxInvitations)
	minRatio := minDownvoteRatio
	maxRatio := maxDownvoteRatio
	maxDownvotes := float64(hardMaxMinDownvotes)
	maxTags := float64(hardMaxTagsPerQuestion)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.qa",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "qa.cfg_enabled",
			},
			{
				Key:            "bountyEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "qa.cfg_bounty_enabled",
			},
			{
				Key:            "minBountyCoins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMinBountyCoins,
				Min:            &minOne,
				Max:            &maxBounty,
				HotReload:      true,
				DescriptionKey: "qa.cfg_min_bounty_coins",
			},
			{
				Key:            "maxBountyCoins",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxBountyCoins,
				Min:            &minOne,
				Max:            &maxBounty,
				HotReload:      true,
				DescriptionKey: "qa.cfg_max_bounty_coins",
			},
			{
				Key:            "defaultBountyTTLHours",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultBountyTTLHours,
				Min:            &minOne,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "qa.cfg_default_bounty_ttl_hours",
			},
			{
				Key:            "maxBountyTTLHours",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxBountyTTLHours,
				Min:            &minOne,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "qa.cfg_max_bounty_ttl_hours",
			},
			{
				Key:            "timeoutZeroEligiblePolicy",
				Type:           runtimecfg.TypeString,
				Default:        api.ZeroEligibleRefund,
				Enum:           []string{api.ZeroEligibleRefund, api.ZeroEligibleTreasury},
				HotReload:      true,
				DescriptionKey: "qa.cfg_timeout_zero_eligible_policy",
			},
			{
				Key:            "maxInvitationsPerQuestion",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxInvitationsPerQuestion,
				Min:            &minOne,
				Max:            &maxInvites,
				HotReload:      true,
				DescriptionKey: "qa.cfg_max_invitations_per_question",
			},
			{
				Key:            "lowQualityDownvoteRatio",
				Type:           runtimecfg.TypeFloat,
				Default:        DefaultLowQualityDownvoteRatio,
				Min:            &minRatio,
				Max:            &maxRatio,
				HotReload:      true,
				DescriptionKey: "qa.cfg_low_quality_downvote_ratio",
			},
			{
				Key:            "lowQualityMinDownvotes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultLowQualityMinDownvotes,
				Min:            &minOne,
				Max:            &maxDownvotes,
				HotReload:      true,
				DescriptionKey: "qa.cfg_low_quality_min_downvotes",
			},
			{
				Key:            "maxTagsPerQuestion",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxTagsPerQuestion,
				Min:            &minOne,
				Max:            &maxTags,
				HotReload:      true,
				DescriptionKey: "qa.cfg_max_tags_per_question",
			},
		},
	}
}
