// Package config declares the dynamic runtimecfg schema for namespace "translation"
// and loads normalized site-wide settings for UGC translation quotas, TTL, and allowlists.
package config

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/expression"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "translation"

	DefaultEnabled            = true
	DefaultMaxTextLength      = 4000
	MinMaxTextLength          = 100
	MaxMaxTextLength          = 20000
	DefaultCacheTTLSeconds    = 604800
	MinCacheTTLSeconds        = 60
	MaxCacheTTLSeconds        = 31536000
	DefaultDailyUserQuota     = 100
	MinDailyUserQuota         = 1
	MaxDailyUserQuota         = 100000
	DefaultDailyGuestQuota    = 20
	MinDailyGuestQuota        = 0
	MaxDailyGuestQuota        = 10000
	DefaultSupportedLanguages = "en,zh-Hans,zh-Hant,ja,ko,fr,de,es,id,vi"
)

// Settings holds the effective dynamic configuration for domains.translation.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled            bool
	MaxTextLength      int
	CacheTTLSeconds    int
	DailyUserQuota     int
	DailyGuestQuota    int
	SupportedLanguages string
}

// Defaults returns the safe baseline configuration when no runtimecfg override is stored.
func Defaults() Settings {
	return Settings{
		Enabled:            DefaultEnabled,
		MaxTextLength:      DefaultMaxTextLength,
		CacheTTLSeconds:    DefaultCacheTTLSeconds,
		DailyUserQuota:     DefaultDailyUserQuota,
		DailyGuestQuota:    DefaultDailyGuestQuota,
		SupportedLanguages: DefaultSupportedLanguages,
	}
}

// Load reads namespace "translation" from reader, falling back to normalized defaults on absence.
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
	if s.MaxTextLength < MinMaxTextLength {
		s.MaxTextLength = def.MaxTextLength
	}
	if s.MaxTextLength > MaxMaxTextLength {
		s.MaxTextLength = MaxMaxTextLength
	}
	if s.CacheTTLSeconds < MinCacheTTLSeconds {
		s.CacheTTLSeconds = def.CacheTTLSeconds
	}
	if s.CacheTTLSeconds > MaxCacheTTLSeconds {
		s.CacheTTLSeconds = MaxCacheTTLSeconds
	}
	if s.DailyUserQuota < MinDailyUserQuota {
		s.DailyUserQuota = def.DailyUserQuota
	}
	if s.DailyUserQuota > MaxDailyUserQuota {
		s.DailyUserQuota = MaxDailyUserQuota
	}
	if s.DailyGuestQuota < MinDailyGuestQuota {
		s.DailyGuestQuota = def.DailyGuestQuota
	}
	if s.DailyGuestQuota > MaxDailyGuestQuota {
		s.DailyGuestQuota = MaxDailyGuestQuota
	}
	langs := ParseSupportedLanguages(s.SupportedLanguages)
	if len(langs) == 0 {
		langs = ParseSupportedLanguages(def.SupportedLanguages)
	}
	s.SupportedLanguages = strings.Join(langs, ",")
	return s
}

// SupportedLanguageList returns the canonical, deduplicated BCP-47 language allowlist.
func (s Settings) SupportedLanguageList() []string {
	langs := ParseSupportedLanguages(s.SupportedLanguages)
	if len(langs) == 0 {
		return ParseSupportedLanguages(DefaultSupportedLanguages)
	}
	return langs
}

// SupportsLanguage reports whether canonicalLang is present in the configured language allowlist.
func (s Settings) SupportsLanguage(canonicalLang string) bool {
	if canonicalLang == "" {
		return false
	}
	return slices.Contains(s.SupportedLanguageList(), canonicalLang)
}

// ParseSupportedLanguages parses a comma-separated list of BCP-47 language tags,
// canonicalizing valid tags and discarding invalid or duplicate entries.
func ParseSupportedLanguages(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		norm := expression.NormalizeLocale(part)
		if norm == "" || !expression.IsCanonicalBCP47(norm) {
			continue
		}
		if !slices.Contains(out, norm) {
			out = append(out, norm)
		}
	}
	return out
}

// SchemaSpec declares the runtimecfg.schemas@1 contract for namespace "translation".
func SchemaSpec() runtimecfg.SchemaSpec {
	minTextLen := float64(MinMaxTextLength)
	maxTextLen := float64(MaxMaxTextLength)
	minTTL := float64(MinCacheTTLSeconds)
	maxTTL := float64(MaxCacheTTLSeconds)
	minUserQuota := float64(MinDailyUserQuota)
	maxUserQuota := float64(MaxDailyUserQuota)
	minGuestQuota := float64(MinDailyGuestQuota)
	maxGuestQuota := float64(MaxDailyGuestQuota)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.translation",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "translation.cfg_enabled",
			},
			{
				Key:            "maxTextLength",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxTextLength,
				Min:            &minTextLen,
				Max:            &maxTextLen,
				HotReload:      true,
				DescriptionKey: "translation.cfg_max_text_length",
			},
			{
				Key:            "cacheTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultCacheTTLSeconds,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "translation.cfg_cache_ttl_seconds",
			},
			{
				Key:            "dailyUserQuota",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDailyUserQuota,
				Min:            &minUserQuota,
				Max:            &maxUserQuota,
				HotReload:      true,
				DescriptionKey: "translation.cfg_daily_user_quota",
			},
			{
				Key:            "dailyGuestQuota",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultDailyGuestQuota,
				Min:            &minGuestQuota,
				Max:            &maxGuestQuota,
				HotReload:      true,
				DescriptionKey: "translation.cfg_daily_guest_quota",
			},
			{
				Key:            "supportedLanguages",
				Type:           runtimecfg.TypeString,
				Default:        DefaultSupportedLanguages,
				HotReload:      true,
				DescriptionKey: "translation.cfg_supported_languages",
			},
		},
	}
}
