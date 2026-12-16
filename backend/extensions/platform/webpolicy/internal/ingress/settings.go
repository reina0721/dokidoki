package ingress

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

type Budget struct {
	Mode                 string  `json:"mode"`
	RatePerSecond        float64 `json:"ratePerSecond"`
	Burst                int     `json:"burst"`
	PeerRatePerSecond    float64 `json:"peerRatePerSecond"`
	PeerBurst            int     `json:"peerBurst"`
	AccountRatePerSecond float64 `json:"accountRatePerSecond"`
	AccountBurst         int     `json:"accountBurst"`
	MaxInFlight          int     `json:"maxInFlight"`
	MaxKeys              int     `json:"maxKeys"`
	IdleTTL              string  `json:"idleTTL"`
	idle                 time.Duration
	inheritedMode        bool
}

func (b Budget) effectivePeerQuota() (float64, int) {
	if b.PeerRatePerSecond > 0 {
		return b.PeerRatePerSecond, b.PeerBurst
	}
	return b.RatePerSecond, b.Burst
}

func (b Budget) effectiveAccountQuota() (float64, int) {
	if b.AccountRatePerSecond > 0 {
		return b.AccountRatePerSecond, b.AccountBurst
	}
	return b.RatePerSecond, b.Burst
}

type Settings struct {
	env         string
	defaultMode string
	budgets     map[admission.Class]Budget
	proxies     []netip.Prefix
	origins     map[string]bool
	enforce     map[admission.Class]bool
}

func validRatePair(ratePerSec float64, burst int) bool {
	if math.IsNaN(ratePerSec) || math.IsInf(ratePerSec, 0) || ratePerSec < 0 || burst < 0 {
		return false
	}
	return (ratePerSec > 0) == (burst > 0)
}

func Load(ctx context.Context, section config.Section) (Settings, error) {
	s := Settings{defaultMode: "observe", budgets: make(map[admission.Class]Budget), origins: make(map[string]bool), enforce: make(map[admission.Class]bool)}
	if err := ctx.Err(); err != nil {
		return s, err
	}
	if section == nil {
		return s, nil
	}
	if rawEnv, ok := section.Lookup("SERVER_ENV"); ok {
		s.env = strings.ToLower(strings.TrimSpace(rawEnv))
		if s.env == "" {
			s.env = "dev"
		}
	}
	defaultMode := "observe"
	if rawMode, _ := section.Lookup("ADMISSION_DEFAULT_MODE"); strings.TrimSpace(rawMode) != "" {
		m := strings.ToLower(strings.TrimSpace(rawMode))
		if m != "observe" && m != "enforce" {
			return s, &config.FieldError{Field: "ADMISSION_DEFAULT_MODE"}
		}
		defaultMode = m
	}
	s.defaultMode = defaultMode
	for _, input := range [...]struct {
		class admission.Class
		key   string
	}{
		{admission.Login, "ADMISSION_LOGIN_POLICY"},
		{admission.Register, "ADMISSION_REGISTER_POLICY"},
		{admission.Mail, "ADMISSION_MAIL_POLICY"},
		{admission.Signing, "ADMISSION_SIGNING_POLICY"},
		{admission.Credentials, "ADMISSION_CREDENTIALS_POLICY"},
		{admission.Guarded, "ADMISSION_GUARDED_POLICY"},
		{admission.Interaction, "ADMISSION_INTERACTION_POLICY"},
		{admission.Lookup, "ADMISSION_LOOKUP_POLICY"},
		{admission.OpenAPI, "ADMISSION_OPENAPI_POLICY"},
	} {
		key := input.key
		raw, _ := section.Lookup(key)
		if raw == "" {
			continue
		}
		p := Budget{MaxKeys: 1024, IdleTTL: "10m"}
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") || dec.Decode(&p) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
			return s, &config.FieldError{Field: key}
		}
		if p.Mode == "" {
			p.inheritedMode = true
			p.Mode = defaultMode
		}
		ttl, err := time.ParseDuration(p.IdleTTL)
		if err != nil || ttl <= 0 || p.MaxKeys <= 0 || p.MaxKeys > 65536 || (p.Mode != "observe" && p.Mode != "enforce") ||
			!validRatePair(p.RatePerSecond, p.Burst) ||
			!validRatePair(p.PeerRatePerSecond, p.PeerBurst) ||
			!validRatePair(p.AccountRatePerSecond, p.AccountBurst) ||
			p.MaxInFlight < 0 {
			return s, &config.FieldError{Field: key}
		}
		p.idle = ttl
		s.budgets[input.class] = p
	}
	list := func(key string, add func(string) bool) error {
		raw, _ := section.Lookup(key)
		if strings.TrimSpace(raw) == "" {
			return nil
		}
		for item := range strings.SplitSeq(raw, ",") {
			if !add(strings.TrimSpace(item)) {
				return &config.FieldError{Field: key}
			}
		}
		return nil
	}
	if err := list("ADMISSION_TRUSTED_PROXIES", func(v string) bool {
		p, err := netip.ParsePrefix(v)
		if err == nil {
			s.proxies = append(s.proxies, p.Masked())
		}
		return err == nil
	}); err != nil {
		return s, err
	}
	if err := list("ADMISSION_ALLOWED_ORIGINS", func(v string) bool {
		key := originKey(v)
		if key != "" {
			s.origins[key] = true
		}
		return key != ""
	}); err != nil {
		return s, err
	}
	if err := list("ADMISSION_ENFORCE_ORIGIN", func(v string) bool {
		c := admission.Class(v)
		if !known(c) {
			return false
		}
		s.enforce[c] = true
		return true
	}); err != nil {
		return s, err
	}
	return s, nil
}

func known(c admission.Class) bool {
	switch c {
	case admission.Login, admission.Register, admission.Mail, admission.Signing,
		admission.Credentials, admission.Guarded, admission.Interaction, admission.Lookup, admission.OpenAPI:
		return true
	}
	return false
}

// Only serialized origins are accepted. Empty queries/fragments, wildcard
// suffixes, dangerous pseudo-schemes, and combined header values are rejected.
func originKey(raw string) string {
	if len(raw) == 0 || len(raw) > 512 || strings.ContainsAny(raw, "?#*@,\\ \t\r\n") {
		return ""
	}
	rawScheme, rest, hasSep := strings.Cut(raw, "://")
	if !hasSep || rest == "" || !validOriginScheme(strings.ToLower(rawScheme)) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(u.Host, "*%\\,") || strings.ContainsAny(raw, "?#") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Zone() != "" {
			return ""
		}
		host = a.String()
	} else {
		for _, b := range []byte(host) {
			if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '.' && b != '-' {
				return ""
			}
		}
	}
	port := u.Port()
	if port == "" {
		if strings.HasSuffix(u.Host, ":") {
			return ""
		}
		switch u.Scheme {
		case "https":
			return u.Scheme + "\x00" + host + "\x00443"
		case "http":
			return u.Scheme + "\x00" + host + "\x0080"
		default:
			return u.Scheme + "\x00" + host + "\x00"
		}
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return ""
	}
	return u.Scheme + "\x00" + host + "\x00" + strconv.FormatUint(number, 10)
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

func isDevLocalOrigin(raw string) bool {
	if originKey(raw) == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	switch u.Scheme {
	case "http", "https":
		if host == "localhost" || host == "tauri.localhost" {
			return true
		}
		a, err := netip.ParseAddr(host)
		return err == nil && a.IsLoopback()
	case "tauri", "capacitor":
		return host == "localhost" && u.Port() == ""
	default:
		return false
	}
}
