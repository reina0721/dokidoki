package security

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
)

const (
	DefaultContentTypeOptions    = "nosniff"
	DefaultFrameOptions          = "DENY"
	DefaultReferrerPolicy        = "strict-origin-when-cross-origin"
	DefaultHSTS                  = "max-age=31536000; includeSubDomains"
	DefaultContentSecurityPolicy = "default-src 'none'; frame-ancestors 'none'"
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
	TrustedProxies    []netip.Prefix
	IsTrustedProxy    func(netip.Addr) bool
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
	staticTrusted := compileTrustedProxyCheck(cfg)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			effective := staticBase
			trustedProxy := staticTrusted
			if dynamicBase != nil {
				dynCfg := dynamicBase(r.Context())
				effective = configToHeaders(dynCfg)
				if dynTrusted := compileTrustedProxyCheck(dynCfg); dynTrusted != nil {
					trustedProxy = dynTrusted
				}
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
			if h.Get("Content-Security-Policy") == "" {
				setHeaderIfEnabled(h, "Content-Security-Policy", defaultCSPForFrameOptions(effective.FrameOptions))
			}

			hsts := effective.HSTS
			if hsts == "" && isHTTPSRequest(r, trustedProxy) {
				hsts = DefaultHSTS
			}
			setHeaderIfEnabled(h, "Strict-Transport-Security", hsts)

			next.ServeHTTP(w, r)
		})
	}
}

func compileTrustedProxyCheck(cfg Config) func(netip.Addr) bool {
	if cfg.IsTrustedProxy != nil {
		return cfg.IsTrustedProxy
	}
	if len(cfg.TrustedProxies) == 0 {
		return nil
	}
	prefixes := make([]netip.Prefix, len(cfg.TrustedProxies))
	for i, p := range cfg.TrustedProxies {
		prefixes[i] = p.Masked()
	}
	return func(addr netip.Addr) bool {
		if !addr.IsValid() || addr.Zone() != "" {
			return false
		}
		unmapped := addr.Unmap()
		for _, prefix := range prefixes {
			if prefix.Contains(unmapped) {
				return true
			}
		}
		return false
	}
}

func defaultCSPForFrameOptions(frameOptions string) string {
	switch {
	case frameOptions == "", strings.EqualFold(frameOptions, "off"), strings.EqualFold(frameOptions, "none"):
		return "default-src 'none'"
	case strings.EqualFold(frameOptions, "SAMEORIGIN"):
		return "default-src 'none'; frame-ancestors 'self'"
	default:
		return DefaultContentSecurityPolicy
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

func isHTTPSRequest(r *http.Request, trustedProxy func(netip.Addr) bool) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if trustedProxy == nil {
		return false
	}
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || ap.Addr().Zone() != "" || !trustedProxy(ap.Addr().Unmap()) {
		return false
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if first, _, ok := strings.Cut(proto, ","); ok {
		proto = first
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}
