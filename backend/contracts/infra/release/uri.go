package release

import (
	"net/url"
	"strings"
)

func hasControlOrSpace(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= 0x20 || c == 0x7f || c == '\\' {
			return true
		}
	}
	return false
}

func allowedScheme(scheme string, allowInsecureHTTP bool) bool {
	return scheme == "https" || (allowInsecureHTTP && scheme == "http")
}

// ValidateEntryURL validates an update index source entry URL without enforcing
// any directory suffix, file extension, or stripping query parameters.
// Both root domains (https://ota.example.com) and arbitrary paths (https://example.com/xx/xx/xx?env=prod) are accepted.
func ValidateEntryURL(rawURL string, allowInsecureHTTP bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > 1024 || hasControlOrSpace(trimmed) || strings.Contains(trimmed, "#") {
		return nil, NewError(ErrInvalidEndpoint, "empty or malformed update source URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.Host == "" {
		return nil, NewError(ErrInvalidEndpoint, "invalid update source URL structure")
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if !allowedScheme(u.Scheme, allowInsecureHTTP) {
		return nil, NewError(ErrInvalidEndpoint, "update source URL requires https scheme")
	}
	if u.Path != "" {
		for seg := range strings.SplitSeq(strings.Trim(u.Path, "/"), "/") {
			if seg == "." || seg == ".." {
				return nil, NewError(ErrInvalidEndpoint, "dot segment in update source URL")
			}
		}
	}
	return u, nil
}

// ResolveURI performs two-step RFC 3986 reference resolution:
//  1. EffectiveBase = Resolve(EffectiveDocURL, SchemaBaseURL)
//  2. TargetURI     = Resolve(EffectiveBase, RefURI)
//
// Relative paths, origin-root paths (/...), and cross-origin custom URLs (including query-string pre-signed URLs)
// are uniformly supported.
func ResolveURI(effectiveDocURL string, schemaBaseURL string, refURI string, allowInsecureHTTP bool) (string, error) {
	docU, err := ValidateEntryURL(effectiveDocURL, allowInsecureHTTP)
	if err != nil {
		return "", err
	}
	baseForResolve := *docU
	if baseForResolve.Path == "" {
		baseForResolve.Path = "/"
	}

	effectiveBase := &baseForResolve
	if trimmedBase := strings.TrimSpace(schemaBaseURL); trimmedBase != "" {
		if len(trimmedBase) > 1024 || hasControlOrSpace(trimmedBase) || strings.Contains(trimmedBase, "#") {
			return "", NewError(ErrInvalidContract, "malformed baseUrl in update schema")
		}
		baseRef, parseErr := url.Parse(trimmedBase)
		if parseErr != nil || baseRef.Opaque != "" || baseRef.User != nil || baseRef.Fragment != "" {
			return "", NewError(ErrInvalidContract, "invalid baseUrl structure in update schema")
		}
		if baseRef.Scheme != "" {
			baseRef.Scheme = strings.ToLower(baseRef.Scheme)
			if !allowedScheme(baseRef.Scheme, allowInsecureHTTP) || baseRef.Host == "" {
				return "", NewError(ErrInvalidContract, "disallowed scheme or empty host in schema baseUrl")
			}
		}
		effectiveBase = effectiveBase.ResolveReference(baseRef)
		if !allowedScheme(strings.ToLower(effectiveBase.Scheme), allowInsecureHTTP) || effectiveBase.Host == "" {
			return "", NewError(ErrInvalidContract, "resolved schema baseUrl violates scheme policy")
		}
	}

	trimmedRef := strings.TrimSpace(refURI)
	if trimmedRef == "" || len(trimmedRef) > 2048 || hasControlOrSpace(trimmedRef) || strings.Contains(trimmedRef, "#") {
		return "", NewError(ErrInvalidContract, "empty or malformed URI reference in update schema")
	}
	ref, err := url.Parse(trimmedRef)
	if err != nil || ref.Opaque != "" || ref.User != nil || ref.Fragment != "" {
		return "", NewError(ErrInvalidContract, "invalid URI reference structure in update schema")
	}
	if ref.Scheme != "" {
		ref.Scheme = strings.ToLower(ref.Scheme)
		if !allowedScheme(ref.Scheme, allowInsecureHTTP) || ref.Host == "" {
			return "", NewError(ErrInvalidContract, "disallowed scheme or empty host in resource URI")
		}
	}

	resolved := effectiveBase.ResolveReference(ref)
	resolved.Scheme = strings.ToLower(resolved.Scheme)
	if !allowedScheme(resolved.Scheme, allowInsecureHTTP) || resolved.Host == "" {
		return "", NewError(ErrInvalidContract, "resolved resource URI violates scheme policy")
	}
	if resolved.Path == "" {
		resolved.Path = "/"
	}
	return resolved.String(), nil
}

// ResolveCandidateURIs normalizes single url and fallback urls[] into a deduplicated ordered list of resolved URIs.
func ResolveCandidateURIs(effectiveDocURL string, schemaBaseURL string, primary string, fallbacks []string, allowInsecureHTTP bool) ([]string, error) {
	rawList := make([]string, 0, 1+len(fallbacks))
	if strings.TrimSpace(primary) != "" {
		rawList = append(rawList, primary)
	}
	for _, u := range fallbacks {
		if strings.TrimSpace(u) != "" {
			rawList = append(rawList, u)
		}
	}
	if len(rawList) == 0 {
		return nil, NewError(ErrInvalidContract, "resource entry declares neither url nor urls")
	}
	seen := make(map[string]bool, len(rawList))
	out := make([]string, 0, len(rawList))
	for _, raw := range rawList {
		resolved, err := ResolveURI(effectiveDocURL, schemaBaseURL, raw, allowInsecureHTTP)
		if err != nil {
			return nil, err
		}
		if !seen[resolved] {
			seen[resolved] = true
			out = append(out, resolved)
		}
	}
	return out, nil
}

// SameOrigin reports whether two URLs share identical scheme and host (case-insensitive, including explicit port).
func SameOrigin(urlA, urlB string) bool {
	ua, errA := url.Parse(strings.TrimSpace(urlA))
	ub, errB := url.Parse(strings.TrimSpace(urlB))
	if errA != nil || errB != nil || ua.Host == "" || ub.Host == "" {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}
