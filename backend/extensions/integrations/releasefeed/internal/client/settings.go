package client

import (
	"context"
	"net/netip"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/release"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.releasefeed"

	DefaultMaxBundleBytes      int64 = 512 << 20 // 512 MiB
	maxBundleBytesCeiling      int64 = 4 << 30
	DefaultPerURLRetryAttempts int   = 2
	maxPerURLRetryAttempts     int   = 5
)

type Settings struct {
	Budget              dependency.Policy
	DefaultFeedURL      string
	TrustedKeys         []release.PublicKey
	AllowedCIDRs        []netip.Prefix
	AllowInsecureHTTP   bool
	MaxBundleBytes      int64
	PerURLRetryAttempts int
}

type DynamicSettings struct {
	DefaultFeedURL      string   `json:"default_feed_url"`
	TrustedPublicKeys   *string  `json:"trusted_public_keys,omitempty"`
	AllowedPrivateCIDRs []string `json:"allowed_private_cidrs,omitempty"`
	AllowInsecureHTTP   bool     `json:"allow_insecure_http"`
	MaxBundleBytes      int64    `json:"max_bundle_bytes"`
	PerURLRetryAttempts int      `json:"per_url_retry_attempts"`
}

func (s Settings) Dynamic() DynamicSettings {
	maxBytes := s.MaxBundleBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBundleBytes
	}
	retries := s.PerURLRetryAttempts
	if retries < 1 || retries > maxPerURLRetryAttempts {
		retries = DefaultPerURLRetryAttempts
	}
	return DynamicSettings{
		DefaultFeedURL:      s.DefaultFeedURL,
		AllowInsecureHTTP:   s.AllowInsecureHTTP,
		MaxBundleBytes:      maxBytes,
		PerURLRetryAttempts: retries,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	out.AllowInsecureHTTP = d.AllowInsecureHTTP

	defaultURL := strings.TrimSpace(d.DefaultFeedURL)
	if defaultURL == "" {
		out.DefaultFeedURL = ""
	} else if _, err := release.ValidateEntryURL(defaultURL, out.AllowInsecureHTTP); err == nil {
		out.DefaultFeedURL = defaultURL
	}

	if d.TrustedPublicKeys != nil {
		if keys, err := release.ParseTrustedKeys(*d.TrustedPublicKeys); err == nil {
			out.TrustedKeys = keys
		}
	}

	if d.AllowedPrivateCIDRs != nil {
		parsed := make([]netip.Prefix, 0, len(d.AllowedPrivateCIDRs))
		valid := true
		for _, tok := range d.AllowedPrivateCIDRs {
			trimmed := strings.TrimSpace(tok)
			if trimmed == "" {
				continue
			}
			pfx, err := netip.ParsePrefix(trimmed)
			if err != nil {
				valid = false
				break
			}
			parsed = append(parsed, pfx.Masked())
		}
		if valid {
			out.AllowedCIDRs = parsed
		}
	}

	if d.MaxBundleBytes > 0 && d.MaxBundleBytes <= maxBundleBytesCeiling {
		out.MaxBundleBytes = d.MaxBundleBytes
	} else if out.MaxBundleBytes <= 0 {
		out.MaxBundleBytes = DefaultMaxBundleBytes
	}

	if d.PerURLRetryAttempts >= 1 && d.PerURLRetryAttempts <= maxPerURLRetryAttempts {
		out.PerURLRetryAttempts = d.PerURLRetryAttempts
	} else if out.PerURLRetryAttempts < 1 || out.PerURLRetryAttempts > maxPerURLRetryAttempts {
		out.PerURLRetryAttempts = DefaultPerURLRetryAttempts
	}
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	minBytes := float64(1)
	maxBytes := float64(maxBundleBytesCeiling)
	minRetries := float64(1)
	maxRetries := float64(maxPerURLRetryAttempts)
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "default_feed_url",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.default_feed_url",
			},
			{
				Key:            "trusted_public_keys",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.trusted_public_keys",
			},
			{
				Key:            "allowed_private_cidrs",
				Type:           runtimecfg.TypeStringList,
				Default:        []string{},
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.allowed_private_cidrs",
			},
			{
				Key:            "allow_insecure_http",
				Type:           runtimecfg.TypeBool,
				Default:        false,
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.allow_insecure_http",
			},
			{
				Key:            "max_bundle_bytes",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultMaxBundleBytes,
				Min:            &minBytes,
				Max:            &maxBytes,
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.max_bundle_bytes",
			},
			{
				Key:            "per_url_retry_attempts",
				Type:           runtimecfg.TypeInt,
				Default:        DefaultPerURLRetryAttempts,
				Min:            &minRetries,
				Max:            &maxRetries,
				Group:          "releasefeed",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.releasefeed.per_url_retry_attempts",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{
			MaxBundleBytes:      DefaultMaxBundleBytes,
			PerURLRetryAttempts: DefaultPerURLRetryAttempts,
		}, nil
	}
	budget, err := dependency.LoadPolicy(s, "UPDATE_FEED_DEPENDENCY_POLICY")
	if err != nil {
		return Settings{}, err
	}

	var allowInsecure bool
	if raw, ok := s.Lookup("UPDATE_ALLOW_INSECURE_HTTP"); ok && strings.TrimSpace(raw) != "" {
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return Settings{}, &configport.FieldError{Field: "UPDATE_ALLOW_INSECURE_HTTP"}
		}
		allowInsecure = parsed
	}

	defaultURL, _ := s.Lookup("UPDATE_DEFAULT_FEED_URL")
	defaultURL = strings.TrimSpace(defaultURL)
	if defaultURL != "" {
		if _, err := release.ValidateEntryURL(defaultURL, allowInsecure); err != nil {
			return Settings{}, &configport.FieldError{Field: "UPDATE_DEFAULT_FEED_URL"}
		}
	}

	rawKeys, _ := s.Lookup("UPDATE_TRUSTED_PUBLIC_KEYS")
	keys, err := release.ParseTrustedKeys(rawKeys)
	if err != nil {
		return Settings{}, &configport.FieldError{Field: "UPDATE_TRUSTED_PUBLIC_KEYS"}
	}

	var cidrs []netip.Prefix
	if rawCIDRs, ok := s.Lookup("UPDATE_ALLOWED_PRIVATE_CIDRS"); ok && strings.TrimSpace(rawCIDRs) != "" {
		for tok := range strings.FieldsFuncSeq(rawCIDRs, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
			pfx, err := netip.ParsePrefix(strings.TrimSpace(tok))
			if err != nil {
				return Settings{}, &configport.FieldError{Field: "UPDATE_ALLOWED_PRIVATE_CIDRS"}
			}
			cidrs = append(cidrs, pfx.Masked())
		}
	}

	maxBytes := DefaultMaxBundleBytes
	if rawMax, ok := s.Lookup("UPDATE_MAX_BUNDLE_BYTES"); ok && strings.TrimSpace(rawMax) != "" {
		n, err := strconv.ParseInt(strings.TrimSpace(rawMax), 10, 64)
		if err != nil || n <= 0 || n > maxBundleBytesCeiling {
			return Settings{}, &configport.FieldError{Field: "UPDATE_MAX_BUNDLE_BYTES"}
		}
		maxBytes = n
	}

	return Settings{
		Budget:              budget,
		DefaultFeedURL:      defaultURL,
		TrustedKeys:         keys,
		AllowedCIDRs:        cidrs,
		AllowInsecureHTTP:   allowInsecure,
		MaxBundleBytes:      maxBytes,
		PerURLRetryAttempts: DefaultPerURLRetryAttempts,
	}, nil
}
