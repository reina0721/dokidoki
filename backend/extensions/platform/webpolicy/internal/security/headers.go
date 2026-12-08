package security

import (
	"context"
	"net/http"
	"strings"
)

const (
	DefaultContentTypeOptions = "nosniff"
	DefaultFrameOptions       = "DENY"
	DefaultReferrerPolicy     = "strict-origin-when-cross-origin"
	DefaultHSTS               = "max-age=31536000; includeSubDomains"
)

// HeaderValues holds HTTP security header overrides. Declared as an unnamed
// struct alias so cross-leaf contributors can return it without importing webpolicy.
type HeaderValues = struct {
	ContentTypeOptions string
	FrameOptions       string
	ReferrerPolicy     string
	HSTS               string
	PermissionsPolicy  string
}

// Provider dynamically resolves per-request security header overrides.
type Provider = func(ctx context.Context) HeaderValues

// Config holds static baseline security header settings loaded from configuration.
type Config struct {
	HSTSHeader        string
	FrameOptions      string
	ReferrerPolicy    string
	PermissionsPolicy string
}

// Middleware returns an HTTP layer that attaches security headers to every response,
// merging static configuration defaults with an optional runtime override provider.
func Middleware(cfg Config, provider Provider) func(http.Handler) http.Handler {
	return MiddlewareWithDynamicBase(cfg, nil, provider)
}

// MiddlewareWithDynamicBase attaches security headers using static defaults overlaid first
// by an optional dynamic base resolver (such as platform.webpolicy runtimecfg) and then by
// an optional slot-contributed security header provider.
func MiddlewareWithDynamicBase(cfg Config, dynamicBase func(context.Context) Config, provider Provider) func(http.Handler) http.Handler {
	staticBase := configToHeaders(cfg)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			effective := staticBase
			if dynamicBase != nil {
				effective = configToHeaders(dynamicBase(r.Context()))
			}
			if provider != nil {
				ov := provider(r.Context())
				if v := cleanHeaderValue(ov.ContentTypeOptions); v != "" {
					effective.ContentTypeOptions = v
				}
				if v := cleanHeaderValue(ov.FrameOptions); v != "" {
					effective.FrameOptions = v
				}
				if v := cleanHeaderValue(ov.ReferrerPolicy); v != "" {
					effective.ReferrerPolicy = v
				}
				if v := cleanHeaderValue(ov.HSTS); v != "" {
					effective.HSTS = v
				}
				if v := cleanHeaderValue(ov.PermissionsPolicy); v != "" {
					effective.PermissionsPolicy = v
				}
			}

			h := w.Header()
			setHeaderIfEnabled(h, "X-Content-Type-Options", effective.ContentTypeOptions)
			setHeaderIfEnabled(h, "X-Frame-Options", effective.FrameOptions)
			setHeaderIfEnabled(h, "Referrer-Policy", effective.ReferrerPolicy)
			setHeaderIfEnabled(h, "Permissions-Policy", effective.PermissionsPolicy)

			hsts := effective.HSTS
			if hsts == "" && isHTTPSRequest(r) {
				hsts = DefaultHSTS
			}
			setHeaderIfEnabled(h, "Strict-Transport-Security", hsts)

			next.ServeHTTP(w, r)
		})
	}
}

func configToHeaders(cfg Config) HeaderValues {
	return HeaderValues{
		ContentTypeOptions: DefaultContentTypeOptions,
		FrameOptions:       fallbackString(cleanHeaderValue(cfg.FrameOptions), DefaultFrameOptions),
		ReferrerPolicy:     fallbackString(cleanHeaderValue(cfg.ReferrerPolicy), DefaultReferrerPolicy),
		HSTS:               cleanHeaderValue(cfg.HSTSHeader),
		PermissionsPolicy:  cleanHeaderValue(cfg.PermissionsPolicy),
	}
}

func fallbackString(val, def string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return def
	}
	return val
}

func cleanHeaderValue(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || strings.ContainsAny(v, "\r\n") {
		return ""
	}
	return v
}

func setHeaderIfEnabled(h http.Header, name, value string) {
	if value == "" || strings.EqualFold(value, "off") || strings.EqualFold(value, "none") {
		return
	}
	h.Set(name, value)
}

func isHTTPSRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}
