// Package extlink validates and verifies user-owned external links via DNS TXT
// records or SSRF-hardened rel="me" HTML link checks.
package extlink

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const (
	MethodDNSTXT = "dns_txt"
	MethodRelMe  = "rel_me"

	StatusUnverified = "unverified"
	StatusPending    = "pending"
	StatusVerified   = "verified"
	StatusFailed     = "failed"

	MaxHTMLBytes = 512 << 10
	MaxURLLength = 512

	dnsRecordPrefix = "_dokidoki-verify."
	txtValuePrefix  = "dokidoki-verify="
)

var (
	ErrInvalidURL          = errors.New("external link must be a valid https URL")
	ErrUnsupportedMethod   = errors.New("unsupported verification method")
	ErrVerifierUnavailable = errors.New("external link verifier unavailable")
)

type TXTResolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

type SafeFetcher interface {
	Fetch(ctx context.Context, rawURL string, headers map[string]string, maxBytes int64) (statusCode int, finalURL string, body []byte, err error)
}

type Verifier struct {
	Resolver      TXTResolver
	HTTPClient    SafeFetcher
	ServerRootURL string
}

// ValidateHTTPSURL enforces strict https:// URLs without embedded credentials.
func ValidateHTTPSURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > MaxURLLength {
		return nil, ErrInvalidURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, ErrInvalidURL
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil {
		return nil, ErrInvalidURL
	}
	u.Scheme = "https"
	return u, nil
}

func DNSRecordHost(rawURL string) string {
	u, err := ValidateHTTPSURL(rawURL)
	if err != nil {
		return ""
	}
	return dnsRecordPrefix + strings.ToLower(u.Hostname())
}

func DNSRecordValue(token string) string {
	if token == "" {
		return ""
	}
	return txtValuePrefix + token
}

func (v Verifier) Verify(ctx context.Context, method, rawURL, token string, uid int64, username string) (bool, error) {
	switch method {
	case MethodDNSTXT:
		return v.VerifyDNSTXT(ctx, rawURL, token)
	case MethodRelMe:
		return v.VerifyRelMe(ctx, rawURL, uid, username)
	default:
		return false, ErrUnsupportedMethod
	}
}

func (v Verifier) VerifyDNSTXT(ctx context.Context, rawURL, token string) (bool, error) {
	u, err := ValidateHTTPSURL(rawURL)
	if err != nil || strings.TrimSpace(token) == "" {
		return false, err
	}
	host := strings.ToLower(u.Hostname())
	expected := txtValuePrefix + token
	resolver := v.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	for _, queryHost := range []string{dnsRecordPrefix + host, host} {
		records, err := resolver.LookupTXT(ctx, queryHost)
		if err != nil {
			continue
		}
		for _, rec := range records {
			if txtMatches(rec, expected) {
				return true, nil
			}
		}
	}
	return false, nil
}

func txtMatches(record, expected string) bool {
	trimmed := strings.TrimSpace(record)
	if trimmed == expected {
		return true
	}
	for _, field := range strings.Fields(trimmed) {
		if strings.Trim(field, `";'`) == expected {
			return true
		}
	}
	return false
}

func (v Verifier) VerifyRelMe(ctx context.Context, rawURL string, uid int64, username string) (bool, error) {
	baseURL, err := ValidateHTTPSURL(rawURL)
	if err != nil {
		return false, err
	}
	if v.HTTPClient == nil {
		return false, ErrVerifierUnavailable
	}
	targets := canonicalProfileTargets(v.ServerRootURL, uid, username)
	if len(targets) == 0 {
		return false, nil
	}
	statusCode, finalURL, body, err := v.HTTPClient.Fetch(ctx, baseURL.String(), map[string]string{
		"Accept":     "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1",
		"User-Agent": "DokiDoki-LinkVerify/1.0",
	}, MaxHTMLBytes)
	if err != nil {
		return false, err
	}
	if statusCode < 200 || statusCode >= 300 {
		return false, nil
	}
	resolveBase := baseURL
	if parsedFinal, pErr := url.Parse(strings.TrimSpace(finalURL)); pErr == nil && parsedFinal.Hostname() != "" {
		resolveBase = parsedFinal
	}
	z := html.NewTokenizer(bytes.NewReader(body))
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if errors.Is(z.Err(), io.EOF) {
				return false, nil
			}
			return false, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			if !hasAttr {
				continue
			}
			tag := strings.ToLower(string(tn))
			if tag != "a" && tag != "link" {
				continue
			}
			var relVal, hrefVal string
			for {
				k, val, more := z.TagAttr()
				key := strings.ToLower(string(k))
				if key == "rel" {
					relVal = string(val)
				} else if key == "href" {
					hrefVal = string(val)
				}
				if !more {
					break
				}
			}
			if !hasRelMe(relVal) || strings.TrimSpace(hrefVal) == "" {
				continue
			}
			ref, parseErr := url.Parse(strings.TrimSpace(hrefVal))
			if parseErr != nil {
				continue
			}
			resolved := normalizeCompareURL(resolveBase.ResolveReference(ref))
			if resolved != "" && targets[resolved] {
				return true, nil
			}
		}
	}
}

func hasRelMe(rel string) bool {
	for _, tok := range strings.Fields(rel) {
		if strings.EqualFold(tok, "me") {
			return true
		}
	}
	return false
}

func canonicalProfileTargets(serverRootURL string, uid int64, username string) map[string]bool {
	root := strings.TrimSpace(serverRootURL)
	if root == "" {
		return nil
	}
	if !strings.Contains(root, "://") {
		root = "https://" + strings.TrimLeft(root, "/")
	}
	u, err := url.Parse(root)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	basePath := strings.TrimRight(u.Path, "/")
	targets := make(map[string]bool, 2)
	if uid > 0 {
		c := *u
		c.Path = basePath + "/users/" + strconv.FormatInt(uid, 10)
		c.RawQuery = ""
		c.Fragment = ""
		if norm := normalizeCompareURL(&c); norm != "" {
			targets[norm] = true
		}
	}
	if trimmedUser := strings.TrimSpace(username); trimmedUser != "" {
		c := *u
		c.Path = basePath + "/@" + trimmedUser
		c.RawQuery = ""
		c.Fragment = ""
		if norm := normalizeCompareURL(&c); norm != "" {
			targets[norm] = true
		}
	}
	return targets
}

func normalizeCompareURL(u *url.URL) string {
	if u == nil || u.Hostname() == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	}
	p := strings.TrimRight(u.Path, "/")
	if strings.HasPrefix(strings.ToLower(p), "/@") || strings.Contains(p, "/@") {
		idx := strings.LastIndex(p, "/@")
		if idx >= 0 {
			p = p[:idx+2] + strings.ToLower(p[idx+2:])
		}
	}
	return scheme + "://" + host + p
}
