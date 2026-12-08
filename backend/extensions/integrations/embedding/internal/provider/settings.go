package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

const (
	Namespace = "integrations.embedding"

	defaultLocalDimensions  = 64
	defaultRemoteDimensions = 1536
	maxDimensions           = 8192
	defaultRemoteModel      = "text-embedding-3-small"
)

type Settings struct {
	Endpoint   string
	APIKey     string
	Model      string
	Dimensions int
}

type DynamicSettings struct {
	Endpoint   string `json:"endpoint"`
	APIKey     string `json:"api_key"`
	Model      string `json:"model"`
	Dimensions *int   `json:"dimensions,omitempty"`
}

func (s Settings) Dynamic() DynamicSettings {
	return DynamicSettings{
		Endpoint: s.Endpoint,
		APIKey:   s.APIKey,
		Model:    s.Model,
	}
}

func applyDynamic(base Settings, d DynamicSettings) Settings {
	out := base
	endpoint := strings.TrimSpace(d.Endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		endpoint = ""
	}
	out.Endpoint = endpoint
	out.APIKey = strings.TrimSpace(d.APIKey)
	out.Model = strings.TrimSpace(d.Model)
	if out.Model == "" && out.Endpoint != "" {
		out.Model = defaultRemoteModel
	}
	switch {
	case d.Dimensions != nil && *d.Dimensions > 0 && *d.Dimensions <= maxDimensions:
		out.Dimensions = *d.Dimensions
	case d.Dimensions != nil && *d.Dimensions == 0:
		if out.Endpoint != "" {
			out.Dimensions = defaultRemoteDimensions
		} else {
			out.Dimensions = defaultLocalDimensions
		}
	default:
		if out.Endpoint != "" && base.Endpoint == "" && (base.Dimensions <= 0 || base.Dimensions == defaultLocalDimensions) {
			out.Dimensions = defaultRemoteDimensions
		} else if out.Endpoint == "" && base.Endpoint != "" && (base.Dimensions <= 0 || base.Dimensions == defaultRemoteDimensions) {
			out.Dimensions = defaultLocalDimensions
		} else if out.Dimensions <= 0 {
			if out.Endpoint != "" {
				out.Dimensions = defaultRemoteDimensions
			} else {
				out.Dimensions = defaultLocalDimensions
			}
		}
	}
	return out
}

func SchemaSpec() runtimecfg.SchemaSpec {
	minDims := float64(0)
	maxDims := float64(maxDimensions)
	return runtimecfg.SchemaSpec{
		Namespace: Namespace,
		Owner:     Namespace,
		Fields: []runtimecfg.FieldSpec{
			{
				Key:            "endpoint",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "embedding",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.embedding.endpoint",
			},
			{
				Key:            "api_key",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Sensitive:      true,
				Group:          "embedding",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.embedding.api_key",
			},
			{
				Key:            "model",
				Type:           runtimecfg.TypeString,
				Default:        "",
				Group:          "embedding",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.embedding.model",
			},
			{
				Key:            "dimensions",
				Type:           runtimecfg.TypeInt,
				Default:        int64(0),
				Min:            &minDims,
				Max:            &maxDims,
				Group:          "embedding",
				HotReload:      true,
				ReloadMode:     runtimecfg.ReloadHot,
				DescriptionKey: "integrations.embedding.dimensions",
			},
		},
	}
}

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
	}
	if s == nil {
		return Settings{Dimensions: defaultLocalDimensions}, nil
	}

	endpoint, _ := s.Lookup("EMBEDDING_ENDPOINT")
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" && !validEndpointURL(endpoint) {
		return Settings{}, configport.InvalidField(s, "EMBEDDING_ENDPOINT")
	}

	apiKey, _ := s.Lookup("EMBEDDING_API_KEY")
	apiKey = strings.TrimSpace(apiKey)

	model, _ := s.Lookup("EMBEDDING_MODEL")
	model = strings.TrimSpace(model)
	if model == "" && endpoint != "" {
		model = defaultRemoteModel
	}

	dims := defaultLocalDimensions
	if endpoint != "" {
		dims = defaultRemoteDimensions
	}
	if rawDims, ok := s.Lookup("EMBEDDING_DIMENSIONS"); ok && strings.TrimSpace(rawDims) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(rawDims))
		if err != nil || parsed <= 0 || parsed > maxDimensions {
			return Settings{}, configport.InvalidField(s, "EMBEDDING_DIMENSIONS")
		}
		dims = parsed
	}

	return Settings{
		Endpoint:   endpoint,
		APIKey:     apiKey,
		Model:      model,
		Dimensions: dims,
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
