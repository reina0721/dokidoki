// Package config declares the dynamic runtimecfg schema for namespace "visualworks"
// and loads normalized site-wide settings for illustration, manga, and photography portfolios.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/visualworks/api"
)

const (
	Namespace = "visualworks"

	DefaultMaxPagesPerPortfolio    = 30
	MinPagesPerPortfolio           = 1
	MaxPagesPerPortfolioLimit      = 100
	DefaultMaxPagesPerMangaChapter = 200
	MinPagesPerMangaChapter        = 1
	MaxPagesPerMangaChapterLimit   = 500
	DefaultMaxOriginalFileBytes    = 52428800 // 50 MiB
	MinOriginalFileBytes           = 1048576  // 1 MiB
	MaxOriginalFileBytesLimit      = 209715200
	DefaultPaletteMaxColors        = 5
	MinPaletteMaxColors            = 1
	MaxPaletteMaxColorsLimit       = 12
	DefaultDownloadURLTTLSeconds   = 300
	MinDownloadURLTTLSeconds       = 30
	MaxDownloadURLTTLSecondsLimit  = 3600
)

// Settings holds effective dynamic configuration values for domains.visualworks.
type Settings struct {
	Enabled                       bool
	MaxPagesPerPortfolio          int
	MaxPagesPerMangaChapter       int
	MaxOriginalFileBytes          int64
	DefaultStripGPS               bool
	DefaultScrubExif              bool
	PaletteMaxColors              int
	DownloadURLTTLSeconds         int
	RequireModerationForSensitive bool
	AIGCDefaultFilterMode         string
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		Enabled:                       true,
		MaxPagesPerPortfolio:          DefaultMaxPagesPerPortfolio,
		MaxPagesPerMangaChapter:       DefaultMaxPagesPerMangaChapter,
		MaxOriginalFileBytes:          DefaultMaxOriginalFileBytes,
		DefaultStripGPS:               true,
		DefaultScrubExif:              false,
		PaletteMaxColors:              DefaultPaletteMaxColors,
		DownloadURLTTLSeconds:         DefaultDownloadURLTTLSeconds,
		RequireModerationForSensitive: false,
		AIGCDefaultFilterMode:         api.AIGCFilterShowAll,
	}
}

// Load reads namespace "visualworks" from reader, falling back to normalized defaults on absence or error.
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
	if s.MaxPagesPerPortfolio < MinPagesPerPortfolio {
		s.MaxPagesPerPortfolio = def.MaxPagesPerPortfolio
	}
	if s.MaxPagesPerPortfolio > MaxPagesPerPortfolioLimit {
		s.MaxPagesPerPortfolio = MaxPagesPerPortfolioLimit
	}
	if s.MaxPagesPerMangaChapter < MinPagesPerMangaChapter {
		s.MaxPagesPerMangaChapter = def.MaxPagesPerMangaChapter
	}
	if s.MaxPagesPerMangaChapter > MaxPagesPerMangaChapterLimit {
		s.MaxPagesPerMangaChapter = MaxPagesPerMangaChapterLimit
	}
	if s.MaxOriginalFileBytes < MinOriginalFileBytes {
		s.MaxOriginalFileBytes = def.MaxOriginalFileBytes
	}
	if s.MaxOriginalFileBytes > MaxOriginalFileBytesLimit {
		s.MaxOriginalFileBytes = MaxOriginalFileBytesLimit
	}
	if s.PaletteMaxColors < MinPaletteMaxColors {
		s.PaletteMaxColors = def.PaletteMaxColors
	}
	if s.PaletteMaxColors > MaxPaletteMaxColorsLimit {
		s.PaletteMaxColors = MaxPaletteMaxColorsLimit
	}
	if s.DownloadURLTTLSeconds < MinDownloadURLTTLSeconds {
		s.DownloadURLTTLSeconds = def.DownloadURLTTLSeconds
	}
	if s.DownloadURLTTLSeconds > MaxDownloadURLTTLSecondsLimit {
		s.DownloadURLTTLSeconds = MaxDownloadURLTTLSecondsLimit
	}
	switch s.AIGCDefaultFilterMode {
	case api.AIGCFilterShowAll, api.AIGCFilterDeprioritize, api.AIGCFilterHideGenerated:
	default:
		s.AIGCDefaultFilterMode = def.AIGCDefaultFilterMode
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "visualworks".
func SchemaSpec() runtimecfg.SchemaSpec {
	minPortfolioPages := float64(MinPagesPerPortfolio)
	maxPortfolioPages := float64(MaxPagesPerPortfolioLimit)
	minMangaPages := float64(MinPagesPerMangaChapter)
	maxMangaPages := float64(MaxPagesPerMangaChapterLimit)
	minFileBytes := float64(MinOriginalFileBytes)
	maxFileBytes := float64(MaxOriginalFileBytesLimit)
	minPalette := float64(MinPaletteMaxColors)
	maxPalette := float64(MaxPaletteMaxColorsLimit)
	minTTL := float64(MinDownloadURLTTLSeconds)
	maxTTL := float64(MaxDownloadURLTTLSecondsLimit)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.visualworks",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				Group:          "general",
				DescriptionKey: "visualworks.cfg_enabled",
			},
			{
				Key:            "maxPagesPerPortfolio",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPagesPerPortfolio,
				Min:            &minPortfolioPages,
				Max:            &maxPortfolioPages,
				HotReload:      true,
				Group:          "limits",
				DescriptionKey: "visualworks.cfg_max_pages_per_portfolio",
			},
			{
				Key:            "maxPagesPerMangaChapter",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPagesPerMangaChapter,
				Min:            &minMangaPages,
				Max:            &maxMangaPages,
				HotReload:      true,
				Group:          "limits",
				DescriptionKey: "visualworks.cfg_max_pages_per_manga_chapter",
			},
			{
				Key:            "maxOriginalFileBytes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxOriginalFileBytes,
				Min:            &minFileBytes,
				Max:            &maxFileBytes,
				HotReload:      true,
				Group:          "limits",
				DescriptionKey: "visualworks.cfg_max_original_file_bytes",
			},
			{
				Key:            "defaultStripGps",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				Group:          "media",
				DescriptionKey: "visualworks.cfg_default_strip_gps",
			},
			{
				Key:            "defaultScrubExif",
				Type:           runtimecfg.TypeBool,
				Default:        false,
				HotReload:      true,
				Group:          "media",
				DescriptionKey: "visualworks.cfg_default_scrub_exif",
			},
			{
				Key:            "paletteMaxColors",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPaletteMaxColors,
				Min:            &minPalette,
				Max:            &maxPalette,
				HotReload:      true,
				Group:          "media",
				DescriptionKey: "visualworks.cfg_palette_max_colors",
			},
			{
				Key:            "downloadUrlTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDownloadURLTTLSeconds,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				Group:          "download",
				DescriptionKey: "visualworks.cfg_download_url_ttl_seconds",
			},
			{
				Key:            "requireModerationForSensitive",
				Type:           runtimecfg.TypeBool,
				Default:        false,
				HotReload:      true,
				Group:          "moderation",
				DescriptionKey: "visualworks.cfg_require_moderation_for_sensitive",
			},
			{
				Key:            "aigcDefaultFilterMode",
				Type:           runtimecfg.TypeString,
				Default:        api.AIGCFilterShowAll,
				Enum:           []string{api.AIGCFilterShowAll, api.AIGCFilterDeprioritize, api.AIGCFilterHideGenerated},
				HotReload:      true,
				Group:          "discovery",
				DescriptionKey: "visualworks.cfg_aigc_default_filter_mode",
			},
		},
	}
}
