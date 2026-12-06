package provider

import (
	"context"
	"net/url"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
)

const (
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

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
