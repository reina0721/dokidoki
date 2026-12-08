// Package config declares the dynamic runtimecfg schema for namespace "cocreate"
// and loads normalized poll, debate, form/export, and remix-depth limits.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "cocreate"

	DefaultEnabled                     = true
	DefaultMaxPollOptions              = 20
	DefaultMaxPollDurationDays         = 90
	DefaultMaxDebateCommentRunes       = 500
	DefaultDebateSwitchCooldownMinutes = 60
	DefaultMaxFormQuestions            = 50
	DefaultMaxFormExportRows           = 50000
	DefaultCSVExportTTLSeconds         = 900
	DefaultMaxRemixDepth               = 16

	MinPollOptions              = 2
	MaxPollOptionsCap           = 50
	MinPollDurationDays         = 1
	MaxPollDurationDaysCap      = 365
	MinDebateCommentRunes       = 20
	MaxDebateCommentRunesCap    = 4000
	MaxDebateSwitchCooldownCap  = 10080
	MinFormQuestions            = 1
	MaxFormQuestionsCap         = 200
	MinFormExportRows           = 100
	MaxFormExportRowsCap        = 200000
	MinCSVExportTTLSeconds      = 60
	MaxCSVExportTTLSecondsCap   = 86400
	MinRemixDepth               = 1
	MaxRemixDepthCap            = 64
)

// Settings holds effective dynamic settings for domains.cocreate.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled                     bool
	MaxPollOptions              int
	MaxPollDurationDays         int
	MaxDebateCommentRunes       int
	DebateSwitchCooldownMinutes int
	MaxFormQuestions            int
	MaxFormExportRows           int
	CSVExportTTLSeconds         int
	MaxRemixDepth               int
}

// Defaults returns the baseline cocreate configuration used when no runtimecfg override exists.
func Defaults() Settings {
	return Settings{
		Enabled:                     DefaultEnabled,
		MaxPollOptions:              DefaultMaxPollOptions,
		MaxPollDurationDays:         DefaultMaxPollDurationDays,
		MaxDebateCommentRunes:       DefaultMaxDebateCommentRunes,
		DebateSwitchCooldownMinutes: DefaultDebateSwitchCooldownMinutes,
		MaxFormQuestions:            DefaultMaxFormQuestions,
		MaxFormExportRows:           DefaultMaxFormExportRows,
		CSVExportTTLSeconds:         DefaultCSVExportTTLSeconds,
		MaxRemixDepth:               DefaultMaxRemixDepth,
	}
}

// Load reads namespace "cocreate" from reader and normalizes out-of-range values to safe bounds.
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
	if s.MaxPollOptions < MinPollOptions {
		s.MaxPollOptions = def.MaxPollOptions
	}
	if s.MaxPollOptions > MaxPollOptionsCap {
		s.MaxPollOptions = MaxPollOptionsCap
	}
	if s.MaxPollDurationDays < MinPollDurationDays {
		s.MaxPollDurationDays = def.MaxPollDurationDays
	}
	if s.MaxPollDurationDays > MaxPollDurationDaysCap {
		s.MaxPollDurationDays = MaxPollDurationDaysCap
	}
	if s.MaxDebateCommentRunes < MinDebateCommentRunes {
		s.MaxDebateCommentRunes = def.MaxDebateCommentRunes
	}
	if s.MaxDebateCommentRunes > MaxDebateCommentRunesCap {
		s.MaxDebateCommentRunes = MaxDebateCommentRunesCap
	}
	if s.DebateSwitchCooldownMinutes < 0 {
		s.DebateSwitchCooldownMinutes = 0
	}
	if s.DebateSwitchCooldownMinutes > MaxDebateSwitchCooldownCap {
		s.DebateSwitchCooldownMinutes = MaxDebateSwitchCooldownCap
	}
	if s.MaxFormQuestions < MinFormQuestions {
		s.MaxFormQuestions = def.MaxFormQuestions
	}
	if s.MaxFormQuestions > MaxFormQuestionsCap {
		s.MaxFormQuestions = MaxFormQuestionsCap
	}
	if s.MaxFormExportRows < MinFormExportRows {
		s.MaxFormExportRows = def.MaxFormExportRows
	}
	if s.MaxFormExportRows > MaxFormExportRowsCap {
		s.MaxFormExportRows = MaxFormExportRowsCap
	}
	if s.CSVExportTTLSeconds < MinCSVExportTTLSeconds {
		s.CSVExportTTLSeconds = def.CSVExportTTLSeconds
	}
	if s.CSVExportTTLSeconds > MaxCSVExportTTLSecondsCap {
		s.CSVExportTTLSeconds = MaxCSVExportTTLSecondsCap
	}
	if s.MaxRemixDepth < MinRemixDepth {
		s.MaxRemixDepth = def.MaxRemixDepth
	}
	if s.MaxRemixDepth > MaxRemixDepthCap {
		s.MaxRemixDepth = MaxRemixDepthCap
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "cocreate".
func SchemaSpec() runtimecfg.SchemaSpec {
	minPollOpts := float64(MinPollOptions)
	maxPollOpts := float64(MaxPollOptionsCap)
	minPollDays := float64(MinPollDurationDays)
	maxPollDays := float64(MaxPollDurationDaysCap)
	minDebateRunes := float64(MinDebateCommentRunes)
	maxDebateRunes := float64(MaxDebateCommentRunesCap)
	minZero := 0.0
	maxCooldown := float64(MaxDebateSwitchCooldownCap)
	minFormQ := float64(MinFormQuestions)
	maxFormQ := float64(MaxFormQuestionsCap)
	minExportRows := float64(MinFormExportRows)
	maxExportRows := float64(MaxFormExportRowsCap)
	minExportTTL := float64(MinCSVExportTTLSeconds)
	maxExportTTL := float64(MaxCSVExportTTLSecondsCap)
	minRemix := float64(MinRemixDepth)
	maxRemix := float64(MaxRemixDepthCap)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.cocreate",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_enabled",
			},
			{
				Key:            "maxPollOptions",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPollOptions,
				Min:            &minPollOpts,
				Max:            &maxPollOpts,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_poll_options",
			},
			{
				Key:            "maxPollDurationDays",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPollDurationDays,
				Min:            &minPollDays,
				Max:            &maxPollDays,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_poll_duration_days",
			},
			{
				Key:            "maxDebateCommentRunes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxDebateCommentRunes,
				Min:            &minDebateRunes,
				Max:            &maxDebateRunes,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_debate_comment_runes",
			},
			{
				Key:            "debateSwitchCooldownMinutes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDebateSwitchCooldownMinutes,
				Min:            &minZero,
				Max:            &maxCooldown,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_debate_switch_cooldown_minutes",
			},
			{
				Key:            "maxFormQuestions",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxFormQuestions,
				Min:            &minFormQ,
				Max:            &maxFormQ,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_form_questions",
			},
			{
				Key:            "maxFormExportRows",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxFormExportRows,
				Min:            &minExportRows,
				Max:            &maxExportRows,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_form_export_rows",
			},
			{
				Key:            "csvExportTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCSVExportTTLSeconds,
				Min:            &minExportTTL,
				Max:            &maxExportTTL,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_csv_export_ttl_seconds",
			},
			{
				Key:            "maxRemixDepth",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxRemixDepth,
				Min:            &minRemix,
				Max:            &maxRemix,
				HotReload:      true,
				DescriptionKey: "cocreate.cfg_max_remix_depth",
			},
		},
	}
}
