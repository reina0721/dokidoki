package provider

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
)

const (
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

func Load(ctx context.Context, s configport.Section) (Settings, error) {
	if err := ctx.Err(); err != nil {
		return Settings{}, err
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
