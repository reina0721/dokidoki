// Package policy defines dynamic runtime configuration defaults, schema, and loader
// for the "oembed" runtimecfg namespace.
package policy

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const Namespace = "oembed"

var (
	androidPkgRe     = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(?:\.[a-zA-Z][a-zA-Z0-9_]*)+$`)
	sha256ColonHexRe = regexp.MustCompile(`^(?:[0-9A-F]{2}:){31}[0-9A-F]{2}$`)
	appleAppIDRe     = regexp.MustCompile(`^[A-Za-z0-9]{10}\.[A-Za-z0-9._-]+$`)
)

// DefaultAppleUniversalLinkPaths returns the default shareable paths matched by Apple Universal Links.
func DefaultAppleUniversalLinkPaths() []string {
	return []string{"/videos/*", "/v/*", "/moments/*", "/articles/*", "/users/*", "/@*", "/circles/*"}
}

// Config holds hot-reloadable provider branding, default embed dimensions, origin allowlists,
// and native App Links / Universal Links / Passkey domain association metadata.
type Config struct {
	ProviderName                  string
	ProviderURL                   string
	DefaultWidth                  int
	DefaultHeight                 int
	AllowedOrigins                []string
	AndroidPackageName            string
	AndroidSha256CertFingerprints []string
	AppleAppIDs                   []string
	AppleUniversalLinkPaths       []string
}

// DefaultConfig returns safe built-in defaults for OpenGraph / Twitter Card / oEmbed responses.
func DefaultConfig() Config {
	return Config{
		ProviderName:                  "DokiDoki",
		ProviderURL:                   "https://dokidoki.example",
		DefaultWidth:                  640,
		DefaultHeight:                 360,
		AllowedOrigins:                []string{},
		AndroidPackageName:            "",
		AndroidSha256CertFingerprints: []string{},
		AppleAppIDs:                   []string{},
		AppleUniversalLinkPaths:       DefaultAppleUniversalLinkPaths(),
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

	pkg := strings.TrimSpace(cfg.AndroidPackageName)
	if androidPkgRe.MatchString(pkg) {
		cfg.AndroidPackageName = pkg
	} else {
		cfg.AndroidPackageName = ""
	}

	fps := make([]string, 0, len(cfg.AndroidSha256CertFingerprints))
	for _, raw := range cfg.AndroidSha256CertFingerprints {
		cand := strings.ToUpper(strings.TrimSpace(raw))
		if sha256ColonHexRe.MatchString(cand) && !slices.Contains(fps, cand) {
			fps = append(fps, cand)
		}
	}
	cfg.AndroidSha256CertFingerprints = fps

	appIDs := make([]string, 0, len(cfg.AppleAppIDs))
	for _, raw := range cfg.AppleAppIDs {
		cand := strings.TrimSpace(raw)
		if appleAppIDRe.MatchString(cand) && !slices.Contains(appIDs, cand) {
			appIDs = append(appIDs, cand)
		}
	}
	cfg.AppleAppIDs = appIDs

	paths := make([]string, 0, len(cfg.AppleUniversalLinkPaths))
	for _, raw := range cfg.AppleUniversalLinkPaths {
		cand := strings.TrimSpace(raw)
		if strings.HasPrefix(cand, "/") && !strings.ContainsAny(cand, "\r\n ") && !slices.Contains(paths, cand) {
			paths = append(paths, cand)
		}
	}
	if len(paths) == 0 {
		paths = DefaultAppleUniversalLinkPaths()
	}
	cfg.AppleUniversalLinkPaths = paths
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
			{
				Key:            "androidPackageName",
				Type:           runtimecfg.TypeString,
				Default:        "",
				HotReload:      true,
				DescriptionKey: "oembed.config.android_package_name",
			},
			{
				Key:            "androidSha256CertFingerprints",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				HotReload:      true,
				DescriptionKey: "oembed.config.android_sha256_cert_fingerprints",
			},
			{
				Key:            "appleAppIds",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				HotReload:      true,
				DescriptionKey: "oembed.config.apple_app_ids",
			},
			{
				Key:            "appleUniversalLinkPaths",
				Type:           runtimecfg.TypeStringList,
				Default:        DefaultAppleUniversalLinkPaths(),
				HotReload:      true,
				DescriptionKey: "oembed.config.apple_universal_link_paths",
			},
		},
	}
}
