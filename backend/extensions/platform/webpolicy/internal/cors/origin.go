package cors

import (
	"context"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Settings struct {
	Environment, RootDomain string
	AllowedOrigins          []string
	SecurityHSTSHeader      string
	SecurityFrameOptions    string
	SecurityReferrerPolicy  string
	SecurityPermissions     string
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{Environment: "dev"}, nil
	}
	environment, _ := s.Lookup("SERVER_ENV")
	if environment == "" {
		environment = "dev"
	}
	root, _ := s.Lookup("SERVER_ROOT_URL")
	result := Settings{Environment: environment, RootDomain: strings.ToLower(strings.TrimPrefix(strings.TrimSpace(root), "."))}
	origins, _ := s.Lookup("CORS_ALLOWED_ORIGINS")
	for item := range strings.SplitSeq(origins, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		u, ok := AppOrigin(item)
		if !ok || strings.Contains(u.Host, "*") {
			return Settings{}, &config.FieldError{Field: "CORS_ALLOWED_ORIGINS"}
		}
		result.AllowedOrigins = append(result.AllowedOrigins, strings.ToLower(item))
	}
	for _, field := range []struct {
		key string
		dst *string
	}{
		{"SECURITY_HSTS_HEADER", &result.SecurityHSTSHeader},
		{"SECURITY_FRAME_OPTIONS", &result.SecurityFrameOptions},
		{"SECURITY_REFERRER_POLICY", &result.SecurityReferrerPolicy},
		{"SECURITY_PERMISSIONS_POLICY", &result.SecurityPermissions},
	} {
		val, _ := s.Lookup(field.key)
		val = strings.TrimSpace(val)
		if strings.ContainsAny(val, "\r\n") {
			return Settings{}, &config.FieldError{Field: field.key}
		}
		*field.dst = val
	}
	return result, nil
}

// HTTPOrigin accepts a bare HTTP(S) origin for credentialed requests.
func HTTPOrigin(raw string) (*url.URL, bool) {
	u, ok := AppOrigin(raw)
	return u, ok && (u.Scheme == "https" || u.Scheme == "http")
}

// AppOrigin validates a serialized HTTP(S) or hybrid WebView custom-scheme origin
// (RFC 3986 scheme ^[a-z][a-z0-9+.-]*$ with non-empty host, no wildcards, userinfo,
// path, query, or fragment, and rejecting dangerous browser pseudo-schemes).
func AppOrigin(raw string) (*url.URL, bool) {
	if raw == "" || len(raw) > 512 || strings.ContainsAny(raw, "?#*@,\\ \t\r\n") {
		return nil, false
	}
	rawScheme, rest, hasSep := strings.Cut(raw, "://")
	if !hasSep || rest == "" || !validOriginScheme(strings.ToLower(rawScheme)) {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, false
	}
	if strings.ContainsAny(u.Host, "*%\\,") || strings.HasSuffix(u.Host, ":") {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Zone() != "" {
			return nil, false
		}
	} else {
		for _, b := range []byte(host) {
			if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '.' && b != '-' {
				return nil, false
			}
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, false
		}
	}
	return u, true
}

func validOriginScheme(scheme string) bool {
	if len(scheme) == 0 || scheme[0] < 'a' || scheme[0] > 'z' {
		return false
	}
	for i := 1; i < len(scheme); i++ {
		b := scheme[i]
		if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '+' && b != '.' && b != '-' {
			return false
		}
	}
	switch scheme {
	case "javascript", "data", "blob", "file", "vbscript", "about":
		return false
	default:
		return true
	}
}
