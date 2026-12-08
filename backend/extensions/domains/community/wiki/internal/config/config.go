// Package config declares the dynamic runtimecfg schema for namespace "wiki"
// and loads normalized site-wide defaults for wiki editing, quotas, and glossary caching.
package config

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "wiki"

	DefaultMaxPendingProposalsPerUser = 20
	MinPendingProposalsPerUser        = 1
	MaxPendingProposalsPerUser        = 200

	DefaultMaxAliasesPerEntry = 20
	MinAliasesPerEntry        = 1
	MaxAliasesPerEntry        = 100

	DefaultGlossaryBatchMaxSize = 50
	MinGlossaryBatchMaxSize     = 1
	MaxGlossaryBatchMaxSize     = 200

	DefaultGlossaryCacheTTLSeconds = 60
	MinGlossaryCacheTTLSeconds     = 1
	MaxGlossaryCacheTTLSeconds     = 3600

	DefaultMaxBodyRunes = 100000
	MinBodyRunes        = 1000
	MaxBodyRunes        = 500000

	DefaultMaxTagsPerEntry = 15
	MinTagsPerEntry        = 1
	MaxTagsPerEntry        = 50
)

// Settings holds the effective dynamic configuration for domains.wiki.
// Exported field names match camelCase runtimecfg keys case-insensitively without struct tags.
type Settings struct {
	Enabled                    bool
	MaxPendingProposalsPerUser int
	MaxAliasesPerEntry         int
	GlossaryBatchMaxSize       int
	GlossaryCacheTTLSeconds    int
	MaxBodyRunes               int
	MaxTagsPerEntry            int
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		Enabled:                    true,
		MaxPendingProposalsPerUser: DefaultMaxPendingProposalsPerUser,
		MaxAliasesPerEntry:         DefaultMaxAliasesPerEntry,
		GlossaryBatchMaxSize:       DefaultGlossaryBatchMaxSize,
		GlossaryCacheTTLSeconds:    DefaultGlossaryCacheTTLSeconds,
		MaxBodyRunes:               DefaultMaxBodyRunes,
		MaxTagsPerEntry:            DefaultMaxTagsPerEntry,
	}
}

// Load reads namespace "wiki" from reader, falling back to normalized defaults on absence.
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
	if s.MaxPendingProposalsPerUser < MinPendingProposalsPerUser {
		s.MaxPendingProposalsPerUser = def.MaxPendingProposalsPerUser
	}
	if s.MaxPendingProposalsPerUser > MaxPendingProposalsPerUser {
		s.MaxPendingProposalsPerUser = MaxPendingProposalsPerUser
	}
	if s.MaxAliasesPerEntry < MinAliasesPerEntry {
		s.MaxAliasesPerEntry = def.MaxAliasesPerEntry
	}
	if s.MaxAliasesPerEntry > MaxAliasesPerEntry {
		s.MaxAliasesPerEntry = MaxAliasesPerEntry
	}
	if s.GlossaryBatchMaxSize < MinGlossaryBatchMaxSize {
		s.GlossaryBatchMaxSize = def.GlossaryBatchMaxSize
	}
	if s.GlossaryBatchMaxSize > MaxGlossaryBatchMaxSize {
		s.GlossaryBatchMaxSize = MaxGlossaryBatchMaxSize
	}
	if s.GlossaryCacheTTLSeconds < MinGlossaryCacheTTLSeconds {
		s.GlossaryCacheTTLSeconds = def.GlossaryCacheTTLSeconds
	}
	if s.GlossaryCacheTTLSeconds > MaxGlossaryCacheTTLSeconds {
		s.GlossaryCacheTTLSeconds = MaxGlossaryCacheTTLSeconds
	}
	if s.MaxBodyRunes < MinBodyRunes {
		s.MaxBodyRunes = def.MaxBodyRunes
	}
	if s.MaxBodyRunes > MaxBodyRunes {
		s.MaxBodyRunes = MaxBodyRunes
	}
	if s.MaxTagsPerEntry < MinTagsPerEntry {
		s.MaxTagsPerEntry = def.MaxTagsPerEntry
	}
	if s.MaxTagsPerEntry > MaxTagsPerEntry {
		s.MaxTagsPerEntry = MaxTagsPerEntry
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "wiki".
func SchemaSpec() runtimecfg.SchemaSpec {
	minPending := float64(MinPendingProposalsPerUser)
	maxPending := float64(MaxPendingProposalsPerUser)
	minAliases := float64(MinAliasesPerEntry)
	maxAliases := float64(MaxAliasesPerEntry)
	minBatch := float64(MinGlossaryBatchMaxSize)
	maxBatch := float64(MaxGlossaryBatchMaxSize)
	minTTL := float64(MinGlossaryCacheTTLSeconds)
	maxTTL := float64(MaxGlossaryCacheTTLSeconds)
	minBody := float64(MinBodyRunes)
	maxBody := float64(MaxBodyRunes)
	minTags := float64(MinTagsPerEntry)
	maxTags := float64(MaxTagsPerEntry)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.wiki",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        true,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_enabled",
			},
			{
				Key:            "maxPendingProposalsPerUser",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxPendingProposalsPerUser,
				Min:            &minPending,
				Max:            &maxPending,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_max_pending_proposals_per_user",
			},
			{
				Key:            "maxAliasesPerEntry",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxAliasesPerEntry,
				Min:            &minAliases,
				Max:            &maxAliases,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_max_aliases_per_entry",
			},
			{
				Key:            "glossaryBatchMaxSize",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultGlossaryBatchMaxSize,
				Min:            &minBatch,
				Max:            &maxBatch,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_glossary_batch_max_size",
			},
			{
				Key:            "glossaryCacheTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultGlossaryCacheTTLSeconds,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_glossary_cache_ttl_seconds",
			},
			{
				Key:            "maxBodyRunes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxBodyRunes,
				Min:            &minBody,
				Max:            &maxBody,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_max_body_runes",
			},
			{
				Key:            "maxTagsPerEntry",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxTagsPerEntry,
				Min:            &minTags,
				Max:            &maxTags,
				HotReload:      true,
				DescriptionKey: "wiki.cfg_max_tags_per_entry",
			},
		},
	}
}
