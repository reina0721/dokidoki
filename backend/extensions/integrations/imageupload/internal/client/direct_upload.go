package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

var errUploadUnavailable = errors.New("Images direct upload unavailable")

type Images struct {
	Settings
	http      *resty.Client
	gate      dependency.Gate
	configErr error
}

func New(s Settings, borrowed *http.Client) *Images {
	return NewWithGate(s, borrowed, nil)
}

func NewWithGate(s Settings, borrowed *http.Client, gate dependency.Gate) *Images {
	adapter := &Images{Settings: s, gate: gate}
	if borrowed == nil || s.Endpoint == "" {
		return adapter
	}
	bound, err := transport.SameOriginClient(borrowed, s.Endpoint)
	if err != nil {
		adapter.configErr = &config.FieldError{Field: "CF_IMAGES_ENDPOINT_URL"}
		return adapter
	}
	adapter.http = resty.NewWithClient(bound)
	return adapter
}

func (images *Images) configured() error {
	if images.Endpoint == "" || images.Token == "" {
		return errors.New("Images configuration is incomplete")
	}
	if images.configErr != nil {
		return images.configErr
	}
	if images.http == nil {
		return errors.New("upload HTTP client is not configured")
	}
	return nil
}

// CheckImage verifies local prerequisites before the domain records its reservation.
func (images *Images) CheckImage(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return images.configured()
}

func (images *Images) SignImage(ctx context.Context, name string, expires time.Time) (destination string, operationErr error) {
	if err := images.configured(); err != nil {
		return "", err
	}
	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, images.gate)
	if err != nil {
		return "", err
	}
	defer func() {
		finish(operationErr != nil && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()
	return images.authorize(ctx, name, expires)
}

func (images *Images) authorize(ctx context.Context, name string, expires time.Time) (string, error) {
	req := images.http.R().SetContext(ctx).SetAuthToken(images.Token).SetDoNotParseResponse(true)
	resp, err := req.SetMultipartFormData(map[string]string{
		"id": name, "expiry": expires.UTC().Format(time.RFC3339),
	}).Post(images.Endpoint)
	if err != nil {
		return "", transport.HTTPFailure(err, errUploadUnavailable)
	}
	defer resp.RawBody().Close()
	var payload struct {
		Success bool
		Result  struct{ UploadURL string }
	}
	if !resp.IsSuccess() || json.NewDecoder(io.LimitReader(resp.RawBody(), 1<<20)).Decode(&payload) != nil || !payload.Success || payload.Result.UploadURL == "" {
		return "", errUploadUnavailable
	}
	return payload.Result.UploadURL, nil
}
