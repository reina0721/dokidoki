// Package config declares the dynamic runtimecfg schema for namespace "circles",
// loads normalized site-wide settings, and provides rank-ladder validation helpers.
package config

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/circles/api"
)

const (
	Namespace     = "circles"
	MaxRankTiers  = 20
	MaxRankRunes  = 32
	MinHotGravity = 0.1
	MaxHotGravity = 5.0
)

// Settings holds the effective dynamic configuration for domains.circles.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	CreationApprovalMode string
	MaxCirclesPerUser    int
	MaxFlairsPerCircle   int
	DailyCheckinBaseExp  int64
	StreakBonusExp       int64
	MaxStreakBonusDays   int
	HotGravity           float64
	DefaultRankLadder    []api.RankTier
}

// DefaultRankLadder returns the site baseline EXP rank ladder for circles without custom tiers.
func DefaultRankLadder() []api.RankTier {
	return []api.RankTier{
		{Level: 1, Title: "Lv.1 Newcomer", MinExp: 0},
		{Level: 2, Title: "Lv.2 Regular", MinExp: 50},
		{Level: 3, Title: "Lv.3 Enthusiast", MinExp: 150},
		{Level: 4, Title: "Lv.4 Contributor", MinExp: 400},
		{Level: 5, Title: "Lv.5 Veteran", MinExp: 1000},
		{Level: 6, Title: "Lv.6 Legend", MinExp: 2500},
	}
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		CreationApprovalMode: api.ApprovalModeManual,
		MaxCirclesPerUser:    5,
		MaxFlairsPerCircle:   20,
		DailyCheckinBaseExp:  10,
		StreakBonusExp:       2,
		MaxStreakBonusDays:   15,
		HotGravity:           1.5,
		DefaultRankLadder:    DefaultRankLadder(),
	}
}

// Load reads namespace "circles" from reader, falling back to normalized defaults on absence.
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
	switch strings.ToLower(strings.TrimSpace(s.CreationApprovalMode)) {
	case api.ApprovalModeAuto:
		s.CreationApprovalMode = api.ApprovalModeAuto
	case api.ApprovalModeManual:
		s.CreationApprovalMode = api.ApprovalModeManual
	default:
		s.CreationApprovalMode = def.CreationApprovalMode
	}
	if s.MaxCirclesPerUser < 1 {
		s.MaxCirclesPerUser = def.MaxCirclesPerUser
	}
	if s.MaxCirclesPerUser > 100 {
		s.MaxCirclesPerUser = 100
	}
	if s.MaxFlairsPerCircle < 1 {
		s.MaxFlairsPerCircle = def.MaxFlairsPerCircle
	}
	if s.MaxFlairsPerCircle > 100 {
		s.MaxFlairsPerCircle = 100
	}
	if s.DailyCheckinBaseExp < 1 {
		s.DailyCheckinBaseExp = def.DailyCheckinBaseExp
	}
	if s.StreakBonusExp < 0 {
		s.StreakBonusExp = def.StreakBonusExp
	}
	if s.MaxStreakBonusDays < 0 {
		s.MaxStreakBonusDays = def.MaxStreakBonusDays
	}
	if s.HotGravity < MinHotGravity || s.HotGravity > MaxHotGravity {
		s.HotGravity = def.HotGravity
	}
	if !ValidateRankLadder(s.DefaultRankLadder) {
		s.DefaultRankLadder = DefaultRankLadder()
	} else {
		s.DefaultRankLadder = CloneRankLadder(s.DefaultRankLadder)
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "circles".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	maxCircles := 100.0
	maxFlairs := 100.0
	maxBaseExp := 1000.0
	maxBonusExp := 500.0
	maxStreakDays := 365.0
	minGravity := MinHotGravity
	maxGravity := MaxHotGravity

	defaultLadder := make([]map[string]any, 0, 6)
	for _, tier := range DefaultRankLadder() {
		defaultLadder = append(defaultLadder, map[string]any{
			"level":  tier.Level,
			"title":  tier.Title,
			"minExp": tier.MinExp,
		})
	}

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.circles",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "creationApprovalMode",
				Type:           runtimecfg.TypeString,
				Default:        api.ApprovalModeManual,
				Enum:           []string{api.ApprovalModeAuto, api.ApprovalModeManual},
				HotReload:      true,
				DescriptionKey: "circles.cfg_creation_approval_mode",
			},
			{
				Key:            "maxCirclesPerUser",
				Type:           runtimecfg.TypeInt,
				Default:        5,
				Min:            &minOne,
				Max:            &maxCircles,
				HotReload:      true,
				DescriptionKey: "circles.cfg_max_circles_per_user",
			},
			{
				Key:            "maxFlairsPerCircle",
				Type:           runtimecfg.TypeInt,
				Default:        20,
				Min:            &minOne,
				Max:            &maxFlairs,
				HotReload:      true,
				DescriptionKey: "circles.cfg_max_flairs_per_circle",
			},
			{
				Key:            "dailyCheckinBaseExp",
				Type:           runtimecfg.TypeInt,
				Default:        10,
				Min:            &minOne,
				Max:            &maxBaseExp,
				HotReload:      true,
				DescriptionKey: "circles.cfg_daily_checkin_base_exp",
			},
			{
				Key:            "streakBonusExp",
				Type:           runtimecfg.TypeInt,
				Default:        2,
				Min:            &minZero,
				Max:            &maxBonusExp,
				HotReload:      true,
				DescriptionKey: "circles.cfg_streak_bonus_exp",
			},
			{
				Key:            "maxStreakBonusDays",
				Type:           runtimecfg.TypeInt,
				Default:        15,
				Min:            &minZero,
				Max:            &maxStreakDays,
				HotReload:      true,
				DescriptionKey: "circles.cfg_max_streak_bonus_days",
			},
			{
				Key:            "hotGravity",
				Type:           runtimecfg.TypeFloat,
				Default:        1.5,
				Min:            &minGravity,
				Max:            &maxGravity,
				HotReload:      true,
				DescriptionKey: "circles.cfg_hot_gravity",
			},
			{
				Key:            "defaultRankLadder",
				Type:           runtimecfg.TypeJSON,
				Default:        defaultLadder,
				HotReload:      true,
				DescriptionKey: "circles.cfg_default_rank_ladder",
			},
		},
	}
}

// ValidateRankLadder verifies a rank ladder has 1..20 sequential tiers starting at level 1 and 0 EXP.
func ValidateRankLadder(ladder []api.RankTier) bool {
	if len(ladder) == 0 || len(ladder) > MaxRankTiers {
		return false
	}
	var prevExp int64 = -1
	for i, tier := range ladder {
		if tier.Level != i+1 {
			return false
		}
		title := strings.TrimSpace(tier.Title)
		if title == "" || utf8.RuneCountInString(title) > MaxRankRunes {
			return false
		}
		if i == 0 {
			if tier.MinExp != 0 {
				return false
			}
		} else if tier.MinExp <= prevExp {
			return false
		}
		prevExp = tier.MinExp
	}
	return true
}

// NormalizeRankLadder trims titles and returns a defensive copy of a validated ladder.
func NormalizeRankLadder(ladder []api.RankTier) []api.RankTier {
	out := make([]api.RankTier, len(ladder))
	for i, tier := range ladder {
		out[i] = api.RankTier{
			Level:  tier.Level,
			Title:  strings.TrimSpace(tier.Title),
			MinExp: tier.MinExp,
		}
	}
	return out
}

// CloneRankLadder returns a defensive copy of ladder.
func CloneRankLadder(ladder []api.RankTier) []api.RankTier {
	return slices.Clone(ladder)
}

// EffectiveLadder returns circleLadder when valid, otherwise fallback (or site defaults).
func EffectiveLadder(circleLadder, fallback []api.RankTier) []api.RankTier {
	if ValidateRankLadder(circleLadder) {
		return CloneRankLadder(circleLadder)
	}
	if ValidateRankLadder(fallback) {
		return CloneRankLadder(fallback)
	}
	return DefaultRankLadder()
}

// ResolveRank finds the highest rank tier whose MinExp <= exp.
func ResolveRank(exp int64, ladder []api.RankTier) (int, string) {
	eff := EffectiveLadder(ladder, nil)
	matched := eff[0]
	for _, tier := range eff {
		if exp >= tier.MinExp {
			matched = tier
		} else {
			break
		}
	}
	return matched.Level, matched.Title
}
