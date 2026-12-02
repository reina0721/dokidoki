package client

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-resty/resty/v2"
)

type Stream struct {
	Settings
	http *resty.Client
}

func New(s Settings, transport *http.Client) *Stream {
	adapter := &Stream{Settings: s}
	if transport == nil {
		return adapter
	}
	// Resty otherwise installs a new pool into a client with a nil Transport.
	if transport.Transport == nil {
		transport = &http.Client{Transport: http.DefaultTransport, Jar: transport.Jar, Timeout: transport.Timeout, CheckRedirect: transport.CheckRedirect}
	}
	adapter.http = resty.NewWithClient(transport)
	return adapter
}

func (s *Stream) Create(ctx context.Context, length, metadata string) (string, error) {
	if s.Endpoint == "" || s.Token == "" {
		return "", errors.New("stream configuration is incomplete")
	}
	if s.http == nil {
		return "", errors.New("upload HTTP client is not configured")
	}
	req := s.http.R().SetContext(ctx).SetAuthToken(s.Token).SetDoNotParseResponse(true)
	resp, err := req.SetContentLength(true).SetHeaders(map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Length": length, "Upload-Metadata": metadata,
	}).Post(s.Endpoint)
	if err != nil {
		return "", err
	}
	defer resp.RawBody().Close()
	location := resp.Header().Get("Location")
	if !resp.IsSuccess() || location == "" {
		return "", errors.New("stream upload location unavailable")
	}
	return location, nil
}
