// Package policy defines dynamic runtime configuration defaults, schema, and loader
// for the "oembed" runtimecfg namespace.
package policy

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "oembed"

// Config holds hot-reloadable provider branding, default embed dimensions, and origin allowlists.
type Config struct {
	ProviderName   string
	ProviderURL    string
	DefaultWidth   int
	DefaultHeight  int
	AllowedOrigins []string
}

// DefaultConfig returns safe built-in defaults for OpenGraph / Twitter Card / oEmbed responses.
func DefaultConfig() Config {
	return Config{
		ProviderName:   "DokiDoki",
		ProviderURL:    "https://dokidoki.example",
		DefaultWidth:   640,
		DefaultHeight:  360,
		AllowedOrigins: []string{},
	}
}

// Load overlays the persisted "oembed" runtimecfg namespace onto defaults.
func Load(ctx context.Context, reader runtimecfg.Reader) Config {
	def := DefaultConfig()
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded, def)
}

func normalize(cfg, def Config) Config {
	cfg.ProviderName = strings.TrimSpace(cfg.ProviderName)
	if cfg.ProviderName == "" {
		cfg.ProviderName = def.ProviderName
	}
	cfg.ProviderURL = strings.TrimRight(strings.TrimSpace(cfg.ProviderURL), "/")
	if cfg.ProviderURL == "" {
		cfg.ProviderURL = def.ProviderURL
	}
	if u, err := url.Parse(cfg.ProviderURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		cfg.ProviderURL = def.ProviderURL
	}
	if cfg.DefaultWidth < 160 || cfg.DefaultWidth > 3840 {
		cfg.DefaultWidth = def.DefaultWidth
	}
	if cfg.DefaultHeight < 90 || cfg.DefaultHeight > 2160 {
		cfg.DefaultHeight = def.DefaultHeight
	}
	cleaned := make([]string, 0, len(cfg.AllowedOrigins))
	for _, raw := range cfg.AllowedOrigins {
		if norm := NormalizeOrigin(raw); norm != "" && !slices.Contains(cleaned, norm) {
			cleaned = append(cleaned, norm)
		}
	}
	cfg.AllowedOrigins = cleaned
	return cfg
}

// NormalizeOrigin extracts a normalized lowercase "scheme://host" origin from raw.
func NormalizeOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return scheme + "://" + strings.ToLower(u.Host)
}

// OriginAllowed reports whether targetOrigin is accepted under cfg.AllowedOrigins.
// When AllowedOrigins is empty, all HTTP(S) origins are allowed; otherwise targetOrigin
// must match an entry in AllowedOrigins or the configured ProviderURL origin.
func (c Config) OriginAllowed(targetOrigin string) bool {
	if len(c.AllowedOrigins) == 0 {
		return true
	}
	norm := NormalizeOrigin(targetOrigin)
	if norm == "" {
		return false
	}
	if slices.Contains(c.AllowedOrigins, norm) {
		return true
	}
	if provOrigin := NormalizeOrigin(c.ProviderURL); provOrigin != "" && norm == provOrigin {
		return true
	}
	return false
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "oembed".
func SchemaSpec() runtimecfg.SchemaSpec {
	def := DefaultConfig()
	minW, maxW := 160.0, 3840.0
	minH, maxH := 90.0, 2160.0
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.oembed",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "providerName",
				Type:           runtimecfg.TypeString,
				Default:        def.ProviderName,
				HotReload:      true,
				DescriptionKey: "oembed.config.provider_name",
			},
			{
				Key:            "providerUrl",
				Type:           runtimecfg.TypeString,
				Default:        def.ProviderURL,
				HotReload:      true,
				DescriptionKey: "oembed.config.provider_url",
			},
			{
				Key:            "defaultWidth",
				Type:           runtimecfg.TypeInt,
				Default:        def.DefaultWidth,
				Min:            &minW,
				Max:            &maxW,
				HotReload:      true,
				DescriptionKey: "oembed.config.default_width",
			},
			{
				Key:            "defaultHeight",
				Type:           runtimecfg.TypeInt,
				Default:        def.DefaultHeight,
				Min:            &minH,
				Max:            &maxH,
				HotReload:      true,
				DescriptionKey: "oembed.config.default_height",
			},
			{
				Key:            "allowedOrigins",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				HotReload:      true,
				DescriptionKey: "oembed.config.allowed_origins",
			},
		},
	}
}
