// Package config declares the dynamic runtimecfg schema for namespace "passkeys"
// and loads static WebAuthn Relying Party configuration from declared config keys.
package config

import (
	"context"
	"encoding/base64"
	"net/url"
	"slices"
	"strings"
	"unicode"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "passkeys"

	DefaultEnabled                  = true
	DefaultRPDisplayName            = "DokiDoki"
	DefaultMaxCredentialsPerAccount = 10
	DefaultChallengeTTLSeconds      = 300
	DefaultUserVerification         = "preferred"
	DefaultAttestationPreference    = "none"
	DefaultAllowDiscoverableLogin   = true

	MinCredentialsPerAccount = 1
	MaxCredentialsPerAccount = 50
	MinChallengeTTLSeconds   = 60
	MaxChallengeTTLSeconds   = 900
)

// StaticSettings holds boot-time Relying Party identity and origin allowlist derived from
// SERVER_ENV, SERVER_ROOT_URL, CORS_ALLOWED_ORIGINS, WEBAUTHN_RP_ID, WEBAUTHN_RP_ORIGINS,
// and WEBAUTHN_RP_NAME.
type StaticSettings struct {
	Environment string
	RPID        string
	RPOrigins   []string
	RPName      string
}

// Settings holds effective dynamic settings for domains.passkeys.
// Exported field names match camelCase runtimecfg keys case-insensitively.
type Settings struct {
	Enabled                  bool
	RPDisplayName            string
	MaxCredentialsPerAccount int
	ChallengeTTLSeconds      int
	UserVerification         string
	AttestationPreference    string
	AllowDiscoverableLogin   bool
}

// Defaults returns the baseline passkeys runtime settings.
func Defaults() Settings {
	return Settings{
		Enabled:                  DefaultEnabled,
		RPDisplayName:            DefaultRPDisplayName,
		MaxCredentialsPerAccount: DefaultMaxCredentialsPerAccount,
		ChallengeTTLSeconds:      DefaultChallengeTTLSeconds,
		UserVerification:         DefaultUserVerification,
		AttestationPreference:    DefaultAttestationPreference,
		AllowDiscoverableLogin:   DefaultAllowDiscoverableLogin,
	}
}

// Load reads namespace "passkeys" from reader, applies static RPName fallback, and normalizes bounds.
func Load(ctx context.Context, reader runtimecfg.Reader, staticRPName string) Settings {
	def := Defaults()
	if name := strings.TrimSpace(staticRPName); name != "" {
		def.RPDisplayName = name
	}
	loaded, _, err := runtimecfg.Load(ctx, reader, Namespace, def)
	if err != nil {
		return def
	}
	return normalize(loaded, def)
}

func normalize(s, def Settings) Settings {
	if strings.TrimSpace(s.RPDisplayName) == "" {
		s.RPDisplayName = def.RPDisplayName
	} else {
		s.RPDisplayName = strings.TrimSpace(s.RPDisplayName)
	}
	if s.MaxCredentialsPerAccount < MinCredentialsPerAccount {
		s.MaxCredentialsPerAccount = def.MaxCredentialsPerAccount
	}
	if s.MaxCredentialsPerAccount > MaxCredentialsPerAccount {
		s.MaxCredentialsPerAccount = MaxCredentialsPerAccount
	}
	if s.ChallengeTTLSeconds < MinChallengeTTLSeconds {
		s.ChallengeTTLSeconds = def.ChallengeTTLSeconds
	}
	if s.ChallengeTTLSeconds > MaxChallengeTTLSeconds {
		s.ChallengeTTLSeconds = MaxChallengeTTLSeconds
	}
	switch strings.ToLower(strings.TrimSpace(s.UserVerification)) {
	case "preferred", "required", "discouraged":
		s.UserVerification = strings.ToLower(strings.TrimSpace(s.UserVerification))
	default:
		s.UserVerification = def.UserVerification
	}
	switch strings.ToLower(strings.TrimSpace(s.AttestationPreference)) {
	case "none", "indirect", "direct":
		s.AttestationPreference = strings.ToLower(strings.TrimSpace(s.AttestationPreference))
	default:
		s.AttestationPreference = def.AttestationPreference
	}
	return s
}

// SchemaSpec declares the runtimecfg.schemas@1 specification for namespace "passkeys".
func SchemaSpec() runtimecfg.SchemaSpec {
	minCreds := float64(MinCredentialsPerAccount)
	maxCreds := float64(MaxCredentialsPerAccount)
	minTTL := float64(MinChallengeTTLSeconds)
	maxTTL := float64(MaxChallengeTTLSeconds)

	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     "domains.passkeys",
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "enabled",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultEnabled,
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_enabled",
			},
			{
				Key:            "rpDisplayName",
				Type:           runtimecfg.TypeString,
				Default:        DefaultRPDisplayName,
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_rp_display_name",
			},
			{
				Key:            "maxCredentialsPerAccount",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxCredentialsPerAccount,
				Min:            &minCreds,
				Max:            &maxCreds,
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_max_credentials_per_account",
			},
			{
				Key:            "challengeTTLSeconds",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultChallengeTTLSeconds,
				Min:            &minTTL,
				Max:            &maxTTL,
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_challenge_ttl_seconds",
			},
			{
				Key:            "userVerification",
				Type:           runtimecfg.TypeString,
				Default:        DefaultUserVerification,
				Enum:           []string{"preferred", "required", "discouraged"},
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_user_verification",
			},
			{
				Key:            "attestationPreference",
				Type:           runtimecfg.TypeString,
				Default:        DefaultAttestationPreference,
				Enum:           []string{"none", "indirect", "direct"},
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_attestation_preference",
			},
			{
				Key:            "allowDiscoverableLogin",
				Type:           runtimecfg.TypeBool,
				Default:        DefaultAllowDiscoverableLogin,
				HotReload:      true,
				DescriptionKey: "passkeys.cfg_allow_discoverable_login",
			},
		},
	}
}

// LoadStatic loads static WebAuthn RP settings from declared configuration keys.
func LoadStatic(ctx context.Context, section configport.Section) (StaticSettings, error) {
	if err := ctx.Err(); err != nil {
		return StaticSettings{}, err
	}
	lookup := func(key string) string {
		if section == nil {
			return ""
		}
		v, _ := section.Lookup(key)
		return strings.TrimSpace(v)
	}

	env := strings.ToLower(lookup("SERVER_ENV"))
	if env == "" {
		env = "dev"
	}
	isDev := env == "dev" || env == "development" || env == "test"

	rpName := lookup("WEBAUTHN_RP_NAME")
	if strings.ContainsAny(rpName, "\r\n") {
		return StaticSettings{}, &configport.FieldError{Field: "WEBAUTHN_RP_NAME"}
	}

	var origins []string
	appendHTTPOrigin := func(origin string) {
		normalized := strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if normalized == "" || slices.Contains(origins, normalized) {
			return
		}
		origins = append(origins, normalized)
	}
	appendExactOrigin := func(origin string) {
		if origin == "" || slices.Contains(origins, origin) {
			return
		}
		origins = append(origins, origin)
	}

	explicitOrigins := lookup("WEBAUTHN_RP_ORIGINS")
	if explicitOrigins != "" {
		for item := range strings.SplitSeq(explicitOrigins, ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			if androidOrigin, ok := parseAndroidAPKKeyHashOrigin(item); ok {
				appendExactOrigin(androidOrigin)
				continue
			}
			u, ok := parseHTTPOrigin(item)
			if !ok || strings.Contains(u.Host, "*") {
				return StaticSettings{}, &configport.FieldError{Field: "WEBAUTHN_RP_ORIGINS"}
			}
			appendHTTPOrigin(u.Scheme + "://" + u.Host)
		}
		if len(origins) == 0 {
			return StaticSettings{}, &configport.FieldError{Field: "WEBAUTHN_RP_ORIGINS"}
		}
	} else {
		if rawCORS := lookup("CORS_ALLOWED_ORIGINS"); rawCORS != "" {
			for item := range strings.SplitSeq(rawCORS, ",") {
				item = strings.TrimSpace(item)
				if item == "" {
					continue
				}
				u, ok := parseHTTPOrigin(item)
				if ok {
					if strings.Contains(u.Host, "*") {
						return StaticSettings{}, &configport.FieldError{Field: "CORS_ALLOWED_ORIGINS"}
					}
					appendHTTPOrigin(u.Scheme + "://" + u.Host)
					continue
				}
				if !isValidCustomSchemeOrigin(item) {
					return StaticSettings{}, &configport.FieldError{Field: "CORS_ALLOWED_ORIGINS"}
				}
			}
		}
		if rawRoot := lookup("SERVER_ROOT_URL"); rawRoot != "" {
			rootOrigin, ok := deriveOriginFromRootURL(rawRoot)
			if !ok {
				return StaticSettings{}, &configport.FieldError{Field: "SERVER_ROOT_URL"}
			}
			appendHTTPOrigin(rootOrigin)
		}
	}

	explicitRPID := lookup("WEBAUTHN_RP_ID")
	var rpID string
	if explicitRPID != "" {
		candidate := strings.ToLower(strings.TrimPrefix(explicitRPID, "."))
		if !isValidRPID(candidate) {
			return StaticSettings{}, &configport.FieldError{Field: "WEBAUTHN_RP_ID"}
		}
		rpID = candidate
	} else if rawRoot := lookup("SERVER_ROOT_URL"); rawRoot != "" {
		if host, ok := deriveHostFromRootURL(rawRoot); ok && isValidRPID(host) {
			rpID = host
		}
	}

	if rpID == "" && len(origins) > 0 {
		for _, orig := range origins {
			if strings.HasPrefix(orig, androidOriginPrefix) {
				continue
			}
			if u, err := url.Parse(orig); err == nil {
				host := strings.ToLower(u.Hostname())
				if isValidRPID(host) {
					rpID = host
					break
				}
			}
		}
	}

	if isDev {
		if rpID == "" {
			rpID = "localhost"
		}
		if len(origins) == 0 {
			for _, devOrigin := range []string{
				"http://localhost:3000",
				"http://localhost:5173",
				"http://localhost:8080",
				"http://localhost",
				"https://localhost",
			} {
				appendHTTPOrigin(devOrigin)
			}
		}
	}

	return StaticSettings{
		Environment: env,
		RPID:        rpID,
		RPOrigins:   origins,
		RPName:      rpName,
	}, nil
}

const androidOriginPrefix = "android:apk-key-hash:"

func parseAndroidAPKKeyHashOrigin(raw string) (string, bool) {
	if !strings.HasPrefix(raw, androidOriginPrefix) {
		return "", false
	}
	hashPart := strings.TrimPrefix(raw, androidOriginPrefix)
	if hashPart == "" || strings.ContainsAny(hashPart, "=*") || strings.IndexFunc(hashPart, unicode.IsSpace) >= 0 {
		return "", false
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(hashPart)
	if err != nil || len(decoded) != 32 {
		return "", false
	}
	return androidOriginPrefix + hashPart, true
}

func isValidCustomSchemeOrigin(raw string) bool {
	if raw == "" || strings.ContainsAny(raw, "?#*@,\\ \t\r\n") {
		return false
	}
	rawScheme, rest, hasSep := strings.Cut(raw, "://")
	if !hasSep || rest == "" {
		return false
	}
	scheme := strings.ToLower(rawScheme)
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
	case "http", "https", "javascript", "data", "blob", "file", "vbscript", "about":
		return false
	}
	u, err := url.Parse(raw)
	return err == nil && u.Opaque == "" && u.Host != "" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.Contains(u.Host, "*")
}

func parseHTTPOrigin(raw string) (*url.URL, bool) {
	if raw == "" {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, false
	}
	if (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, false
	}
	return u, true
}

func deriveOriginFromRootURL(raw string) (string, bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" || u.User != nil || strings.Contains(u.Host, "*") {
			return "", false
		}
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host), true
	}
	host := strings.ToLower(strings.TrimPrefix(trimmed, "."))
	if !isValidRPID(host) {
		return "", false
	}
	return "https://" + host, true
}

func deriveHostFromRootURL(raw string) (string, bool) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
		u, err := url.Parse(trimmed)
		if err != nil || u.Hostname() == "" {
			return "", false
		}
		return strings.ToLower(u.Hostname()), true
	}
	host := strings.ToLower(strings.TrimPrefix(trimmed, "."))
	if host == "" {
		return "", false
	}
	return host, true
}

func isValidRPID(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.ContainsAny(host, ":/\\?#@*") {
		return false
	}
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
				return false
			}
		}
	}
	return true
}
