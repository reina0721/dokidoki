// Package api declares the public types and security-header policy schema
// owned by domains.runtimeconfig.
package api

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

// SecurityHeadersPolicy holds runtime-editable HTTP security response headers.
type SecurityHeadersPolicy struct {
	Enabled           bool
	HSTS              string
	FrameOptions      string
	ReferrerPolicy    string
	PermissionsPolicy string
}

// securityHeadersJSON is the private wire DTO decoded from the "security.headers" namespace.
type securityHeadersJSON struct {
	Enabled           bool   `json:"enabled"`
	HSTS              string `json:"hsts"`
	FrameOptions      string `json:"frameOptions"`
	ReferrerPolicy    string `json:"referrerPolicy"`
	PermissionsPolicy string `json:"permissionsPolicy"`
}

// DefaultSecurityHeadersPolicy returns the hardened default security headers policy.
func DefaultSecurityHeadersPolicy() SecurityHeadersPolicy {
	return SecurityHeadersPolicy{
		Enabled:           true,
		HSTS:              "max-age=31536000; includeSubDomains",
		FrameOptions:      "DENY",
		ReferrerPolicy:    "strict-origin-when-cross-origin",
		PermissionsPolicy: "camera=(), microphone=(), geolocation=()",
	}
}

// NewSecurityHeadersReader returns an O(1) lock-free policy reader backed by runtimecfg.Snapshot
// when reader supports live snapshots, falling back gracefully to on-demand reads.
func NewSecurityHeadersReader(reader runtimecfg.Reader) func(context.Context) SecurityHeadersPolicy {
	def := DefaultSecurityHeadersPolicy()
	snap := runtimecfg.NewSnapshot(reader, "security.headers", securityHeadersJSON{
		Enabled:           def.Enabled,
		HSTS:              def.HSTS,
		FrameOptions:      def.FrameOptions,
		ReferrerPolicy:    def.ReferrerPolicy,
		PermissionsPolicy: def.PermissionsPolicy,
	})
	return func(ctx context.Context) SecurityHeadersPolicy {
		if snap != nil {
			raw := snap.Get()
			return SecurityHeadersPolicy{
				Enabled:           raw.Enabled,
				HSTS:              raw.HSTS,
				FrameOptions:      raw.FrameOptions,
				ReferrerPolicy:    raw.ReferrerPolicy,
				PermissionsPolicy: raw.PermissionsPolicy,
			}
		}
		cfg, _, _ := LoadSecurityHeaders(ctx, reader)
		return cfg
	}
}

// DefaultSecurityHeadersSchema declares the runtimecfg schema for "security.headers".
func DefaultSecurityHeadersSchema() runtimecfg.SchemaSpec {
	defaults := DefaultSecurityHeadersPolicy()
	return runtimecfg.SchemaSpec{
		Namespace: "security.headers",
		Owner:     "domains.runtimeconfig",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Group:          "security",
				Type:           runtimecfg.TypeBool,
				Default:        defaults.Enabled,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "security.headers.enabled",
			},
			{
				Key:            "hsts",
				Type:           runtimecfg.TypeString,
				Default:        defaults.HSTS,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "security.headers.hsts",
			},
			{
				Key:            "frameOptions",
				Type:           runtimecfg.TypeString,
				Default:        defaults.FrameOptions,
				Enum:           []string{"DENY", "SAMEORIGIN", ""},
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "security.headers.frame_options",
			},
			{
				Key:            "referrerPolicy",
				Type:           runtimecfg.TypeString,
				Default:        defaults.ReferrerPolicy,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "security.headers.referrer_policy",
			},
			{
				Key:            "permissionsPolicy",
				Type:           runtimecfg.TypeString,
				Default:        defaults.PermissionsPolicy,
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "security.headers.permissions_policy",
			},
		},
	}
}

// LoadSecurityHeaders loads the active "security.headers" namespace overlaid on defaults.
func LoadSecurityHeaders(ctx context.Context, reader runtimecfg.Reader) (SecurityHeadersPolicy, int64, error) {
	def := DefaultSecurityHeadersPolicy()
	loaded, ver, err := runtimecfg.Load(ctx, reader, "security.headers", securityHeadersJSON{
		Enabled:           def.Enabled,
		HSTS:              def.HSTS,
		FrameOptions:      def.FrameOptions,
		ReferrerPolicy:    def.ReferrerPolicy,
		PermissionsPolicy: def.PermissionsPolicy,
	})
	if err != nil {
		return def, ver, err
	}
	return SecurityHeadersPolicy{
		Enabled:           loaded.Enabled,
		HSTS:              loaded.HSTS,
		FrameOptions:      loaded.FrameOptions,
		ReferrerPolicy:    loaded.ReferrerPolicy,
		PermissionsPolicy: loaded.PermissionsPolicy,
	}, ver, nil
}
