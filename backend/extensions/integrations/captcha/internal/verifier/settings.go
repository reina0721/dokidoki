package verifier

import (
	"context"
	"net/url"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.captcha"

	DriverBuiltin   = "builtin"
	DriverTurnstile = "turnstile"
	DriverHCaptcha  = "hcaptcha"

	defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	defaultHCaptchaVerifyURL  = "https://api.hcaptcha.com/siteverify"
)

type Settings struct {
	Driver    string `json:"driver"`
	SiteKey   string `json:"site_key"`
	Secret    string `json:"secret"`
	VerifyURL string `json:"verify_url"`
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "driver",
				Type:           runtimecfg.TypeString,
				Default:        DriverBuiltin,
				Enum:           []string{DriverBuiltin, DriverTurnstile, DriverHCaptcha},
				Group:          "captcha",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.captcha.driver",
			},
			{
				Key:            "site_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "captcha",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.captcha.site_key",
			},
			{
				Key:            "secret",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "captcha",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.captcha.secret",
			},
			{
				Key:            "verify_url",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "captcha",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.captcha.verify_url",
			},
		},
	}
}

func normalizeSettings(s Settings) Settings {
	driver := strings.ToLower(strings.TrimSpace(s.Driver))
	if driver == "" {
		driver = DriverBuiltin
	}
	s.Driver = driver
	s.SiteKey = strings.TrimSpace(s.SiteKey)
	s.Secret = strings.TrimSpace(s.Secret)
	s.VerifyURL = strings.TrimSpace(s.VerifyURL)
	if s.VerifyURL != "" && !validHTTPURL(s.VerifyURL) {
		s.VerifyURL = ""
	}
	if s.VerifyURL == "" {
		switch driver {
		case DriverTurnstile:
			s.VerifyURL = defaultTurnstileVerifyURL
		case DriverHCaptcha:
			s.VerifyURL = defaultHCaptchaVerifyURL
		}
	}
	return s
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{Driver: DriverBuiltin}, nil
	}

	rawDriver, _ := s.Lookup("CAPTCHA_DRIVER")
	driver := strings.ToLower(strings.TrimSpace(rawDriver))
	if driver == "" {
		driver = DriverBuiltin
	}
	switch driver {
	case DriverBuiltin, DriverTurnstile, DriverHCaptcha:
	default:
		return Settings{}, configport.InvalidField(s, "CAPTCHA_DRIVER")
	}

	secret, _ := s.Lookup("CAPTCHA_SECRET")
	secret = strings.TrimSpace(secret)

	verifyURL, _ := s.Lookup("CAPTCHA_VERIFY_URL")
	verifyURL = strings.TrimSpace(verifyURL)
	if verifyURL != "" {
		if !validHTTPURL(verifyURL) {
			return Settings{}, configport.InvalidField(s, "CAPTCHA_VERIFY_URL")
		}
	} else {
		switch driver {
		case DriverTurnstile:
			verifyURL = defaultTurnstileVerifyURL
		case DriverHCaptcha:
			verifyURL = defaultHCaptchaVerifyURL
		}
	}

	return Settings{
		Driver:    driver,
		Secret:    secret,
		VerifyURL: verifyURL,
	}, ctx.Err()
}

func validHTTPURL(raw string) bool {
	if strings.ContainsAny(raw, " \\\r\n\t#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
