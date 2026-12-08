package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.translate"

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

type DynamicSettings struct {
	Driver         string `json:"driver"`
	Endpoint       string `json:"endpoint"`
	APIKey         string `json:"api_key"`
	Model          string `json:"model"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

func (s Settings) Dynamic() DynamicSettings {
	secs := int(s.Timeout / time.Second)
	if secs <= 0 {
		secs = defaultTimeoutSeconds
	}
	driver := s.Driver
	if driver == "" {
		driver = DriverSandbox
	}
	return DynamicSettings{
		Driver:         driver,
		Endpoint:       s.Endpoint,
		APIKey:         s.APIKey,
		Model:          s.Model,
		TimeoutSeconds: secs,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	driver := strings.ToLower(strings.TrimSpace(d.Driver))
	if driver == "" {
		driver = DriverSandbox
	}
	out.Driver = driver

	endpoint := strings.TrimSpace(d.Endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		endpoint = ""
	}
	out.Endpoint = endpoint
	out.APIKey = strings.TrimSpace(d.APIKey)
	out.Model = strings.TrimSpace(d.Model)
	if out.Model == "" && out.Driver == DriverOpenAICompat {
		out.Model = defaultOpenAIModel
	}
	secs := d.TimeoutSeconds
	if secs <= 0 || secs > maxTimeoutSeconds {
		secs = defaultTimeoutSeconds
	}
	out.Timeout = time.Duration(secs) * time.Second
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	minTimeout := float64(1)
	maxTimeout := float64(maxTimeoutSeconds)
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "driver",
				Type:           runtimecfg.TypeString,
				Default:        DriverSandbox,
				Enum:           []string{DriverSandbox, DriverLibreTranslate, DriverOpenAICompat},
				Group:          "translate",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.translate.driver",
			},
			{
				Key:            "endpoint",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "translate",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.translate.endpoint",
			},
			{
				Key:            "api_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "translate",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.translate.api_key",
			},
			{
				Key:            "model",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "translate",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.translate.model",
			},
			{
				Key:            "timeout_seconds",
				Type:           runtimecfg.TypeInt,
				Default:        int64(defaultTimeoutSeconds),
				Min:            &minTimeout,
				Max:            &maxTimeout,
				Group:          "translate",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.translate.timeout_seconds",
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
			Driver:  DriverSandbox,
			Timeout: time.Duration(defaultTimeoutSeconds) * time.Second,
		}, nil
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
