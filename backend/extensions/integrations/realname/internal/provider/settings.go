package provider

import (
	"context"
	"net/url"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.realname"

	ModeDisabled = "disabled"
	ModeHTTP     = "http"
	ModeSandbox  = "sandbox"
)

type Settings struct {
	Mode     string
	Endpoint string
	APIKey   string
	Budget   dependency.Policy
}

type DynamicSettings struct {
	Mode     string `json:"mode"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
}

func (s Settings) Dynamic() DynamicSettings {
	mode := s.Mode
	if mode == "" {
		mode = ModeDisabled
	}
	return DynamicSettings{
		Mode:     mode,
		Endpoint: s.Endpoint,
		APIKey:   s.APIKey,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	mode := strings.ToLower(strings.TrimSpace(d.Mode))
	if mode == "" {
		mode = ModeDisabled
	}
	out.Mode = mode
	endpoint := strings.TrimSpace(d.Endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		endpoint = ""
	}
	out.Endpoint = endpoint
	out.APIKey = strings.TrimSpace(d.APIKey)
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "mode",
				Type:           runtimecfg.TypeString,
				Default:        ModeDisabled,
				Enum:           []string{ModeDisabled, ModeHTTP, ModeSandbox},
				Group:          "realname",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.realname.mode",
			},
			{
				Key:            "endpoint",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "realname",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.realname.endpoint",
			},
			{
				Key:            "api_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "realname",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.realname.api_key",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{Mode: ModeDisabled}, nil
	}

	rawMode, _ := s.Lookup("REALNAME_PROVIDER_MODE")
	mode := strings.ToLower(strings.TrimSpace(rawMode))
	if mode == "" {
		mode = ModeDisabled
	}
	switch mode {
	case ModeDisabled, ModeHTTP, ModeSandbox:
	default:
		return Settings{}, configport.InvalidField(s, "REALNAME_PROVIDER_MODE")
	}

	endpoint, _ := s.Lookup("REALNAME_PROVIDER_ENDPOINT")
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		return Settings{}, configport.InvalidField(s, "REALNAME_PROVIDER_ENDPOINT")
	}

	apiKey, _ := s.Lookup("REALNAME_PROVIDER_API_KEY")
	apiKey = strings.TrimSpace(apiKey)

	budget, err := dependency.LoadPolicy(s, "REALNAME_PROVIDER_DEPENDENCY_POLICY")
	if err != nil {
		return Settings{}, err
	}

	return Settings{
		Mode:     mode,
		Endpoint: endpoint,
		APIKey:   apiKey,
		Budget:   budget,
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
