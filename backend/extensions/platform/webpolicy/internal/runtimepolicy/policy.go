// Package runtimepolicy declares the dynamic runtimecfg schema and lock-free snapshot reader
// for namespace "platform.webpolicy".
package runtimepolicy

import (
	"context"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "platform.webpolicy"

	DefaultFrameOptions       = "DENY"
	DefaultReferrerPolicy     = "strict-origin-when-cross-origin"
	DefaultAdmissionMode      = "observe"
	AdmissionModeObserve      = "observe"
	AdmissionModeEnforce      = "enforce"
)

// DynamicPolicy holds the hot-reloadable Console settings for platform.webpolicy.
type DynamicPolicy struct {
	CORSAllowedOrigins        []string `json:"cors_allowed_origins,omitempty"`
	SecurityHSTSHeader        string   `json:"security_hsts_header"`
	SecurityFrameOptions      string   `json:"security_frame_options"`
	SecurityReferrerPolicy    string   `json:"security_referrer_policy"`
	SecurityPermissionsPolicy string   `json:"security_permissions_policy"`
	AdmissionDefaultMode      string   `json:"admission_default_mode"`
}

// SchemaSpec declares the runtimecfg.schemas@1 schema for "platform.webpolicy".
func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "cors_allowed_origins",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				Group:          "cors",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.cors_allowed_origins",
			},
			{
				Key:            "security_hsts_header",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "security",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.security_hsts_header",
			},
			{
				Key:            "security_frame_options",
				Type:           runtimecfg.TypeString,
				Default:        DefaultFrameOptions,
				Group:          "security",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.security_frame_options",
			},
			{
				Key:            "security_referrer_policy",
				Type:           runtimecfg.TypeString,
				Default:        DefaultReferrerPolicy,
				Group:          "security",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.security_referrer_policy",
			},
			{
				Key:            "security_permissions_policy",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "security",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.security_permissions_policy",
			},
			{
				Key:            "admission_default_mode",
				Type:           runtimecfg.TypeString,
				Default:        DefaultAdmissionMode,
				Enum:           []string{AdmissionModeObserve, AdmissionModeEnforce},
				Group:          "admission",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "platform.webpolicy.admission_default_mode",
			},
		},
	}
}

// Reader wraps a runtimecfg.Snapshot[DynamicPolicy] with graceful fallback for non-SnapshotProvider readers.
type Reader struct {
	defaults DynamicPolicy
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicPolicy]
	liveSnap bool
}

// NewReader creates a Reader overlaying Console overrides in "platform.webpolicy" onto defaults.
// defaults.CORSAllowedOrigins is always kept nil inside the snapshot template so JSON decoding
// never mutates a caller-owned slice backing array.
func NewReader(r runtimecfg.Reader, defaults DynamicPolicy) *Reader {
	defaults.CORSAllowedOrigins = nil
	if strings.TrimSpace(defaults.AdmissionDefaultMode) == "" {
		defaults.AdmissionDefaultMode = DefaultAdmissionMode
	}
	out := &Reader{
		defaults: defaults,
		reader:   r,
	}
	if r != nil {
		_, out.liveSnap = r.(runtimecfg.SnapshotProvider)
		out.snap = runtimecfg.NewSnapshot(r, Namespace, defaults)
	}
	return out
}

// Get returns the current effective DynamicPolicy.
func (r *Reader) Get(ctx context.Context) DynamicPolicy {
	if r == nil {
		return DynamicPolicy{}
	}
	if r.snap != nil && r.liveSnap {
		return r.snap.Get()
	}
	if r.reader != nil {
		if ctx == nil {
			ctx = context.Background()
		}
		if loaded, _, err := runtimecfg.Load(ctx, r.reader, Namespace, r.defaults); err == nil {
			return loaded
		}
	}
	return r.defaults
}
