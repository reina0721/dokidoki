// Package config declares the dynamic runtimecfg schema for namespace "search"
// and loads normalized federated search, degradation, hot-board, and visual search settings.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace                 = "search"
	MinHotDecayHalfLifeHours  = 1.0
	MaxHotDecayHalfLifeHours  = 168.0
	MinHotWindowHours         = 1
	MaxHotWindowHours         = 720
	MinHotBoardCacheSeconds   = 5
	MaxHotBoardCacheSeconds   = 3600
	MinMaxHistoryPerUser      = 1
	MaxMaxHistoryPerUser      = 500
	MinMaxSuggestCandidates   = 10
	MaxMaxSuggestCandidates   = 2000
	MinLevenshteinMaxDistance = 1
	MaxLevenshteinMaxDistance = 5
	MaxImageHammingDistance   = 64
)

// Settings holds the effective dynamic configuration for domains.search.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	DegradeToLocal          bool
	AutoEmbedOnIndex        bool
	DefaultSemanticAlpha    float64
	DefaultImageMaxDistance int
	HotDecayHalfLifeHours   float64
	HotWindowHours          int
	HotBoardCacheSeconds    int
	MaxHistoryPerUser       int
	MaxSuggestCandidates    int
	LevenshteinMaxDistance  int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is persisted.
func Defaults() Settings {
	return Settings{
		DegradeToLocal:          true,
		AutoEmbedOnIndex:        true,
		DefaultSemanticAlpha:    0.5,
		DefaultImageMaxDistance: 12,
		HotDecayHalfLifeHours:   12.0,
		HotWindowHours:          72,
		HotBoardCacheSeconds:    60,
		MaxHistoryPerUser:       50,
		MaxSuggestCandidates:    200,
		LevenshteinMaxDistance:  2,
	}
}

// Load reads namespace "search" from reader, falling back to normalized defaults on absence.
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
	if s.DefaultSemanticAlpha < 0 || s.DefaultSemanticAlpha > 1 {
		s.DefaultSemanticAlpha = def.DefaultSemanticAlpha
	}
	if s.DefaultImageMaxDistance < 0 || s.DefaultImageMaxDistance > MaxImageHammingDistance {
		s.DefaultImageMaxDistance = def.DefaultImageMaxDistance
	}
	if s.HotDecayHalfLifeHours < MinHotDecayHalfLifeHours || s.HotDecayHalfLifeHours > MaxHotDecayHalfLifeHours {
		s.HotDecayHalfLifeHours = def.HotDecayHalfLifeHours
	}
	if s.HotWindowHours < MinHotWindowHours || s.HotWindowHours > MaxHotWindowHours {
		s.HotWindowHours = def.HotWindowHours
	}
	if s.HotBoardCacheSeconds < MinHotBoardCacheSeconds || s.HotBoardCacheSeconds > MaxHotBoardCacheSeconds {
		s.HotBoardCacheSeconds = def.HotBoardCacheSeconds
	}
	if s.MaxHistoryPerUser < MinMaxHistoryPerUser || s.MaxHistoryPerUser > MaxMaxHistoryPerUser {
		s.MaxHistoryPerUser = def.MaxHistoryPerUser
	}
	if s.MaxSuggestCandidates < MinMaxSuggestCandidates || s.MaxSuggestCandidates > MaxMaxSuggestCandidates {
		s.MaxSuggestCandidates = def.MaxSuggestCandidates
	}
	if s.LevenshteinMaxDistance < MinLevenshteinMaxDistance || s.LevenshteinMaxDistance > MaxLevenshteinMaxDistance {
		s.LevenshteinMaxDistance = def.LevenshteinMaxDistance
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "search".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	maxAlpha := 1.0
	maxImgDist := float64(MaxImageHammingDistance)
	minHalfLife := MinHotDecayHalfLifeHours
	maxHalfLife := MaxHotDecayHalfLifeHours
	minWindow := float64(MinHotWindowHours)
	maxWindow := float64(MaxHotWindowHours)
	minCache := float64(MinHotBoardCacheSeconds)
	maxCache := float64(MaxHotBoardCacheSeconds)
	minHist := float64(MinMaxHistoryPerUser)
	maxHist := float64(MaxMaxHistoryPerUser)
	minSuggest := float64(MinMaxSuggestCandidates)
	maxSuggest := float64(MaxMaxSuggestCandidates)
	minLev := float64(MinLevenshteinMaxDistance)
	maxLev := float64(MaxLevenshteinMaxDistance)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.search",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "degradeToLocal",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "search.cfg_degrade_to_local",
			},
			{
				Key:            "autoEmbedOnIndex",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "search.cfg_auto_embed_on_index",
			},
			{
				Key:            "defaultSemanticAlpha",
				Type:           runtimecfg.TypeFloat,
				Default:        0.5,
				Min:            &minZero,
				Max:            &maxAlpha,
				HotReload:      true,
				DescriptionKey: "search.cfg_default_semantic_alpha",
			},
			{
				Key:            "defaultImageMaxDistance",
				Type:           runtimecfg.TypeInt,
				Default:        12,
				Min:            &minZero,
				Max:            &maxImgDist,
				HotReload:      true,
				DescriptionKey: "search.cfg_default_image_max_distance",
			},
			{
				Key:            "hotDecayHalfLifeHours",
				Type:           runtimecfg.TypeFloat,
				Default:        12.0,
				Min:            &minHalfLife,
				Max:            &maxHalfLife,
				HotReload:      true,
				DescriptionKey: "search.cfg_hot_decay_half_life_hours",
			},
			{
				Key:            "hotWindowHours",
				Type:           runtimecfg.TypeInt,
				Default:        72,
				Min:            &minWindow,
				Max:            &maxWindow,
				HotReload:      true,
				DescriptionKey: "search.cfg_hot_window_hours",
			},
			{
				Key:            "hotBoardCacheSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        60,
				Min:            &minCache,
				Max:            &maxCache,
				HotReload:      true,
				DescriptionKey: "search.cfg_hot_board_cache_seconds",
			},
			{
				Key:            "maxHistoryPerUser",
				Type:           runtimecfg.TypeInt,
				Default:        50,
				Min:            &minHist,
				Max:            &maxHist,
				HotReload:      true,
				DescriptionKey: "search.cfg_max_history_per_user",
			},
			{
				Key:            "maxSuggestCandidates",
				Type:           runtimecfg.TypeInt,
				Default:        200,
				Min:            &minSuggest,
				Max:            &maxSuggest,
				HotReload:      true,
				DescriptionKey: "search.cfg_max_suggest_candidates",
			},
			{
				Key:            "levenshteinMaxDistance",
				Type:           runtimecfg.TypeInt,
				Default:        2,
				Min:            &minLev,
				Max:            &maxLev,
				HotReload:      true,
				DescriptionKey: "search.cfg_levenshtein_max_distance",
			},
		},
	}
}
