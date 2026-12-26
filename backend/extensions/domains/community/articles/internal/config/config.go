// Package config declares the dynamic runtimecfg schema for namespace "articles"
// and loads normalized site-wide publishing review, trial-preview, attachment,
// hotness decay, and password unlock token settings.
package config

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "articles"

	ReviewModeRiskTiered      = "risk_tiered"
	ReviewModeStrictPreReview = "strict_pre_review"

	MinHotGravity = 0.2
	MaxHotGravity = 5.0
)

// Settings holds effective dynamic configuration for domains.articles.
type Settings struct {
	PublishReviewMode        string
	DefaultPreviewBlocks     int
	MaxAttachmentsPerArticle int
	HotGravity               float64
	UnlockTokenTTLHours      int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		PublishReviewMode:        ReviewModeRiskTiered,
		DefaultPreviewBlocks:     3,
		MaxAttachmentsPerArticle: 16,
		HotGravity:               1.5,
		UnlockTokenTTLHours:      168,
	}
}

// Load reads namespace "articles" from reader, falling back to normalized defaults on absence.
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
	switch strings.ToLower(strings.TrimSpace(s.PublishReviewMode)) {
	case ReviewModeStrictPreReview:
		s.PublishReviewMode = ReviewModeStrictPreReview
	default:
		s.PublishReviewMode = ReviewModeRiskTiered
	}
	if s.DefaultPreviewBlocks < 1 {
		s.DefaultPreviewBlocks = def.DefaultPreviewBlocks
	}
	if s.DefaultPreviewBlocks > 20 {
		s.DefaultPreviewBlocks = 20
	}
	if s.MaxAttachmentsPerArticle < 0 {
		s.MaxAttachmentsPerArticle = def.MaxAttachmentsPerArticle
	}
	if s.MaxAttachmentsPerArticle > 64 {
		s.MaxAttachmentsPerArticle = 64
	}
	if s.HotGravity < MinHotGravity || s.HotGravity > MaxHotGravity {
		s.HotGravity = def.HotGravity
	}
	if s.UnlockTokenTTLHours < 1 {
		s.UnlockTokenTTLHours = def.UnlockTokenTTLHours
	}
	if s.UnlockTokenTTLHours > 8760 {
		s.UnlockTokenTTLHours = 8760
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "articles".
func SchemaSpec() runtimecfg.SchemaSpec {
	minZero := 0.0
	minOne := 1.0
	maxPreview := 20.0
	maxAttachments := 64.0
	minGravity := MinHotGravity
	maxGravity := MaxHotGravity
	maxTTL := 8760.0

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.articles",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "publishReviewMode",
				Type:           runtimecfg.TypeString,
				Default:        ReviewModeRiskTiered,
				Enum:           []string{ReviewModeRiskTiered, ReviewModeStrictPreReview},
				HotReload:      true,
				DescriptionKey: "articles.cfg_publish_review_mode",
			},
			{
				Key:            "defaultPreviewBlocks",
				Type:           runtimecfg.TypeInt,
				Default:        3,
				Min:            &minOne,
				Max:            &maxPreview,
				HotReload:      true,
				DescriptionKey: "articles.cfg_default_preview_blocks",
			},
			{
				Key:            "maxAttachmentsPerArticle",
				Type:           runtimecfg.TypeInt,
				Default:        16,
				Min:            &minZero,
				Max:            &maxAttachments,
				HotReload:      true,
				DescriptionKey: "articles.cfg_max_attachments_per_article",
			},
			{
				Key:            "hotGravity",
				Type:           runtimecfg.TypeFloat,
				Default:        1.5,
				Min:            &minGravity,
				Max:            &maxGravity,
				HotReload:      true,
				DescriptionKey: "articles.cfg_hot_gravity",
			},
			{
				Key:            "unlockTokenTTLHours",
				Type:           runtimecfg.TypeInt,
				Default:        168,
				Min:            &minOne,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "articles.cfg_unlock_token_ttl_hours",
			},
		},
	}
}
