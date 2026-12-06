// Package config declares the dynamic runtimecfg schema for namespace "federation"
// with federation disabled by default so instances incur zero impact unless opted in.
package config

import (
	"context"
	"slices"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "federation"

	DefaultEnabled              = false
	DefaultInstanceDomain       = "dokidoki.example"
	DefaultAtprotoEnabled       = false
	DefaultAllowedDomains       = ""
	DefaultBlockedDomains       = ""
	DefaultMaxInboxBodyBytes    = 262144
	DefaultRequireHTTPSignature = true

	MinInboxBodyBytes = 4096
	MaxInboxBodyBytes = 4194304
)

// Settings holds effective dynamic settings for domains.federation.
// Exported field names match camelCase runtimecfg keys case-insensitively without json tags.
type Settings struct {
	Enabled              bool
	InstanceDomain       string
	AtprotoEnabled       bool
	AllowedDomains       string
	BlockedDomains       string
	MaxInboxBodyBytes    int
	RequireHTTPSignature bool
}

// Defaults returns the safe baseline configuration (federation disabled by default).
func Defaults() Settings {
	return Settings{
		Enabled:              DefaultEnabled,
		InstanceDomain:       DefaultInstanceDomain,
		AtprotoEnabled:       DefaultAtprotoEnabled,
		AllowedDomains:       DefaultAllowedDomains,
		BlockedDomains:       DefaultBlockedDomains,
		MaxInboxBodyBytes:    DefaultMaxInboxBodyBytes,
		RequireHTTPSignature: DefaultRequireHTTPSignature,
	}
}

// Load reads namespace "federation" from reader and normalizes values to safe bounds.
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
	domain := strings.ToLower(strings.TrimSpace(s.InstanceDomain))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimPrefix(domain, "http://")
	domain = strings.TrimRight(domain, "/")
	if domain == "" {
		domain = def.InstanceDomain
	}
	s.InstanceDomain = domain
	if s.MaxInboxBodyBytes < MinInboxBodyBytes {
		s.MaxInboxBodyBytes = def.MaxInboxBodyBytes
	}
	if s.MaxInboxBodyBytes > MaxInboxBodyBytes {
		s.MaxInboxBodyBytes = MaxInboxBodyBytes
	}
	return s
}

// ParseDomainCSV splits a comma-separated domain list into normalized lowercase hostnames.
func ParseDomainCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		d := strings.ToLower(strings.TrimSpace(part))
		if d == "" || slices.Contains(out, d) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "federation".
func SchemaSpec() runtimecfg.SchemaSpec {
	minBody := float64(MinInboxBodyBytes)
	maxBody := float64(MaxInboxBodyBytes)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.federation",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "federation.cfg_enabled",
			},
			{
				Key:            "instanceDomain",
				Type:           runtimecfg.TypeString,
				Default:        DefaultInstanceDomain,
				HotReload:      true,
				DescriptionKey: "federation.cfg_instance_domain",
			},
			{
				Key:            "atprotoEnabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultAtprotoEnabled,
				HotReload:      true,
				DescriptionKey: "federation.cfg_atproto_enabled",
			},
			{
				Key:            "allowedDomains",
				Type:           runtimecfg.TypeString,
				Default:        DefaultAllowedDomains,
				HotReload:      true,
				DescriptionKey: "federation.cfg_allowed_domains",
			},
			{
				Key:            "blockedDomains",
				Type:           runtimecfg.TypeString,
				Default:        DefaultBlockedDomains,
				HotReload:      true,
				DescriptionKey: "federation.cfg_blocked_domains",
			},
			{
				Key:            "maxInboxBodyBytes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxInboxBodyBytes,
				Min:            &minBody,
				Max:            &maxBody,
				HotReload:      true,
				DescriptionKey: "federation.cfg_max_inbox_body_bytes",
			},
			{
				Key:            "requireHTTPSignature",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultRequireHTTPSignature,
				HotReload:      true,
				DescriptionKey: "federation.cfg_require_http_signature",
			},
		},
	}
}
