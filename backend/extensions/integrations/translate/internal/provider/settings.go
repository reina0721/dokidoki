package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
	DriverSandbox        = "sandbox"
	DriverLibreTranslate = "libretranslate"
	DriverOpenAICompat   = "openai_compat"

	defaultTimeoutSeconds = 15
	maxTimeoutSeconds     = 120
	defaultOpenAIModel    = "gpt-4o-mini"
)

type Settings struct {
	Driver   string
	Endpoint string
	APIKey   string
	Model    string
	Timeout  time.Duration
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}

	rawDriver, _ := s.Lookup("TRANSLATE_DRIVER")
	driver := strings.ToLower(strings.TrimSpace(rawDriver))
	if driver == "" {
		driver = DriverSandbox
	}
	switch driver {
	case DriverSandbox, DriverLibreTranslate, DriverOpenAICompat:
	default:
		return Settings{}, configport.InvalidField(s, "TRANSLATE_DRIVER")
	}

	endpoint, _ := s.Lookup("TRANSLATE_ENDPOINT")
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		return Settings{}, configport.InvalidField(s, "TRANSLATE_ENDPOINT")
	}

	apiKey, _ := s.Lookup("TRANSLATE_API_KEY")
	apiKey = strings.TrimSpace(apiKey)

	model, _ := s.Lookup("TRANSLATE_MODEL")
	model = strings.TrimSpace(model)
	if model == "" && driver == DriverOpenAICompat {
		model = defaultOpenAIModel
	}

	timeout := time.Duration(defaultTimeoutSeconds) * time.Second
	if rawTimeout, ok := s.Lookup("TRANSLATE_TIMEOUT_SECONDS"); ok && strings.TrimSpace(rawTimeout) != "" {
		secs, err := strconv.Atoi(strings.TrimSpace(rawTimeout))
		if err != nil || secs <= 0 || secs > maxTimeoutSeconds {
			return Settings{}, configport.InvalidField(s, "TRANSLATE_TIMEOUT_SECONDS")
		}
		timeout = time.Duration(secs) * time.Second
	}

	return Settings{
		Driver:   driver,
		Endpoint: endpoint,
		APIKey:   apiKey,
		Model:    model,
		Timeout:  timeout,
	}, ctx.Err()
}

func validEndpointURL(raw string) bool {
	if strings.ContainsAny(raw, " \\\r\n\t#") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Fragment != "" {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
