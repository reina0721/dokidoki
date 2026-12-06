// Package config declares the dynamic runtimecfg schema for namespace "discovery"
// and loads normalized recommendation, ranking, cold-start, and geospatial settings.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace           = "discovery"
	MinHotGravity       = 0.1
	MaxHotGravity       = 5.0
	MinGeoPrecision     = 4
	MaxGeoPrecision     = 9
	MaxScatterWindow    = 20
	MaxDedupeHours      = 720
	MaxColdStartFollows = 1000000
)

// Settings holds the effective dynamic configuration for domains.discovery.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	CFWeight              float64
	TagWeight             float64
	HotWeight             float64
	HotGravity            float64
	ViewWeight            float64
	LikeWeight            float64
	CoinWeight            float64
	FavoriteWeight        float64
	CommentWeight         float64
	RepostWeight          float64
	AuthorScatterWindow   int
	ExposureDedupeHours   int
	ColdStartMaxFollowers int64
	ColdStartSharePercent int
	DefaultGeoPrecision   int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is persisted.
func Defaults() Settings {
	return Settings{
		CFWeight:              0.35,
		TagWeight:             0.30,
		HotWeight:             0.35,
		HotGravity:            1.5,
		ViewWeight:            1.0,
		LikeWeight:            5.0,
		CoinWeight:            10.0,
		FavoriteWeight:        8.0,
		CommentWeight:         6.0,
		RepostWeight:          12.0,
		AuthorScatterWindow:   3,
		ExposureDedupeHours:   72,
		ColdStartMaxFollowers: 1000,
		ColdStartSharePercent: 15,
		DefaultGeoPrecision:   5,
	}
}

// Load reads namespace "discovery" from reader, falling back to normalized defaults on absence.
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
	if s.CFWeight < 0 || s.CFWeight > 10 {
		s.CFWeight = def.CFWeight
	}
	if s.TagWeight < 0 || s.TagWeight > 10 {
		s.TagWeight = def.TagWeight
	}
	if s.HotWeight < 0 || s.HotWeight > 10 {
		s.HotWeight = def.HotWeight
	}
	if s.HotGravity < MinHotGravity || s.HotGravity > MaxHotGravity {
		s.HotGravity = def.HotGravity
	}
	if s.ViewWeight < 0 || s.ViewWeight > 100 {
		s.ViewWeight = def.ViewWeight
	}
	if s.LikeWeight < 0 || s.LikeWeight > 100 {
		s.LikeWeight = def.LikeWeight
	}
	if s.CoinWeight < 0 || s.CoinWeight > 100 {
		s.CoinWeight = def.CoinWeight
	}
	if s.FavoriteWeight < 0 || s.FavoriteWeight > 100 {
		s.FavoriteWeight = def.FavoriteWeight
	}
	if s.CommentWeight < 0 || s.CommentWeight > 100 {
		s.CommentWeight = def.CommentWeight
	}
	if s.RepostWeight < 0 || s.RepostWeight > 100 {
		s.RepostWeight = def.RepostWeight
	}
	if s.AuthorScatterWindow < 1 {
		s.AuthorScatterWindow = def.AuthorScatterWindow
	}
	if s.AuthorScatterWindow > MaxScatterWindow {
		s.AuthorScatterWindow = MaxScatterWindow
	}
	if s.ExposureDedupeHours < 1 {
		s.ExposureDedupeHours = def.ExposureDedupeHours
	}
	if s.ExposureDedupeHours > MaxDedupeHours {
		s.ExposureDedupeHours = MaxDedupeHours
	}
	if s.ColdStartMaxFollowers < 0 {
		s.ColdStartMaxFollowers = def.ColdStartMaxFollowers
	}
	if s.ColdStartMaxFollowers > MaxColdStartFollows {
		s.ColdStartMaxFollowers = MaxColdStartFollows
	}
	if s.ColdStartSharePercent < 0 {
		s.ColdStartSharePercent = 0
	}
	if s.ColdStartSharePercent > 100 {
		s.ColdStartSharePercent = 100
	}
	if s.DefaultGeoPrecision < MinGeoPrecision || s.DefaultGeoPrecision > MaxGeoPrecision {
		s.DefaultGeoPrecision = def.DefaultGeoPrecision
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "discovery".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	maxBlend := 10.0
	minGravity := MinHotGravity
	maxGravity := MaxHotGravity
	maxMetricWeight := 100.0
	maxScatter := float64(MaxScatterWindow)
	maxDedupe := float64(MaxDedupeHours)
	maxFollowers := float64(MaxColdStartFollows)
	maxPercent := 100.0
	minGeo := float64(MinGeoPrecision)
	maxGeo := float64(MaxGeoPrecision)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.discovery",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "cfWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        0.35,
				Min:            &minZero,
				Max:            &maxBlend,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_cf_weight",
			},
			{
				Key:            "tagWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        0.30,
				Min:            &minZero,
				Max:            &maxBlend,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_tag_weight",
			},
			{
				Key:            "hotWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        0.35,
				Min:            &minZero,
				Max:            &maxBlend,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_hot_weight",
			},
			{
				Key:            "hotGravity",
				Type:           runtimecfg.TypeFloat,
				Default:        1.5,
				Min:            &minGravity,
				Max:            &maxGravity,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_hot_gravity",
			},
			{
				Key:            "viewWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        1.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_view_weight",
			},
			{
				Key:            "likeWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        5.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_like_weight",
			},
			{
				Key:            "coinWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        10.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_coin_weight",
			},
			{
				Key:            "favoriteWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        8.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_favorite_weight",
			},
			{
				Key:            "commentWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        6.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_comment_weight",
			},
			{
				Key:            "repostWeight",
				Type:           runtimecfg.TypeFloat,
				Default:        12.0,
				Min:            &minZero,
				Max:            &maxMetricWeight,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_repost_weight",
			},
			{
				Key:            "authorScatterWindow",
				Type:           runtimecfg.TypeInt,
				Default:        3,
				Min:            &minOne,
				Max:            &maxScatter,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_author_scatter_window",
			},
			{
				Key:            "exposureDedupeHours",
				Type:           runtimecfg.TypeInt,
				Default:        72,
				Min:            &minOne,
				Max:            &maxDedupe,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_exposure_dedupe_hours",
			},
			{
				Key:            "coldStartMaxFollowers",
				Type:           runtimecfg.TypeInt,
				Default:        1000,
				Min:            &minZero,
				Max:            &maxFollowers,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_cold_start_max_followers",
			},
			{
				Key:            "coldStartSharePercent",
				Type:           runtimecfg.TypeInt,
				Default:        15,
				Min:            &minZero,
				Max:            &maxPercent,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_cold_start_share_percent",
			},
			{
				Key:            "defaultGeoPrecision",
				Type:           runtimecfg.TypeInt,
				Default:        5,
				Min:            &minGeo,
				Max:            &maxGeo,
				HotReload:      true,
				DescriptionKey: "discovery.cfg_default_geo_precision",
			},
		},
	}
}
