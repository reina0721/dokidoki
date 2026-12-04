package client

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/videoupload/api"
	"net/http"
	"strconv"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

var (
	errUploadUnavailable = errors.New("stream upload location unavailable")
	ErrInvalidByteCount  = errors.New("upload byte count must be positive")
)

type Stream struct {
	Settings
	http      *resty.Client
	gate      dependency.Gate
	configErr error
}

func New(s Settings, borrowed *http.Client) *Stream {
	return NewWithGate(s, borrowed, nil)
}

func NewWithGate(s Settings, borrowed *http.Client, gate dependency.Gate) *Stream {
	adapter := &Stream{Settings: s, gate: gate}
	if borrowed == nil || s.Endpoint == "" {
		return adapter
	}
	bound, err := transport.SameOriginClient(borrowed, s.Endpoint)
	if err != nil {
		adapter.configErr = &config.FieldError{Field: "VIDEO_UPLOAD_ENDPOINT"}
		return adapter
	}
	adapter.http = resty.NewWithClient(bound)
	return adapter
}

func (s *Stream) Reserve(ctx context.Context, in api.UploadRequest) (api.UploadGrant, error) {
	if in.ByteCount == nil || *in.ByteCount <= 0 {
		return api.UploadGrant{}, ErrInvalidByteCount
	}
	length := strconv.FormatInt(*in.ByteCount, 10)
	location, err := s.create(ctx, length, in.Metadata)
	return api.UploadGrant{Destination: location}, err
}

func (s *Stream) create(ctx context.Context, length, metadata string) (location string, operationErr error) {
	if s.Endpoint == "" || s.Token == "" {
		return "", errors.New("stream configuration is incomplete")
	}
	if s.configErr != nil {
		return "", s.configErr
	}
	if s.http == nil {
		return "", errors.New("upload HTTP client is not configured")
	}
	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return "", err
	}
	defer func() {
		finish(operationErr != nil && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()
	req := s.http.R().SetContext(ctx).SetAuthToken(s.Token).SetDoNotParseResponse(true)
	resp, err := req.SetContentLength(true).SetHeaders(map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Length": length, "Upload-Metadata": metadata,
	}).Post(s.Endpoint)
	if err != nil {
		return "", transport.HTTPFailure(err, errUploadUnavailable)
	}
	defer resp.RawBody().Close()
	location = resp.Header().Get("Location")
	if !resp.IsSuccess() || location == "" {
		return "", errUploadUnavailable
	}
	return location, nil
}
