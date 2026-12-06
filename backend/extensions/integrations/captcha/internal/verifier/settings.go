package verifier

import (
	"context"
	"net/url"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	DriverBuiltin   = "builtin"
	DriverTurnstile = "turnstile"
	DriverHCaptcha  = "hcaptcha"

	defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	defaultHCaptchaVerifyURL  = "https://api.hcaptcha.com/siteverify"
)

type Settings struct {
	Driver    string
	Secret    string
	VerifyURL string
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
