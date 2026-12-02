package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/internal/naming"
)

type Images struct {
	Settings
	http *resty.Client
}

func New(s Settings, transport *http.Client) *Images {
	adapter := &Images{Settings: s}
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

func (images *Images) AvatarUpload(ctx context.Context, uid int64) (string, string, error) {
	return images.directUpload(ctx, naming.Avatar(uid))
}

func (images *Images) VideoCover(ctx context.Context, uid int64) (string, string, error) {
	return images.directUpload(ctx, naming.VideoCover(uid))
}

func (images *Images) GroupCover(ctx context.Context, uuid string) (string, string, error) {
	return images.directUpload(ctx, naming.GroupCover(uuid))
}

func (images *Images) directUpload(ctx context.Context, prefix string) (string, string, error) {
	if images.Endpoint == "" || images.Token == "" {
		return "", "", errors.New("Images configuration is incomplete")
	}
	if images.http == nil {
		return "", "", errors.New("upload HTTP client is not configured")
	}
	req := images.http.R().SetContext(ctx).SetAuthToken(images.Token).SetDoNotParseResponse(true)
	now := time.Now().UTC()
	name := naming.Name(prefix, now)
	resp, err := req.SetMultipartFormData(map[string]string{
		"id": name, "expiry": now.Add(660 * time.Second).Format(time.RFC3339),
	}).Post(images.Endpoint)
	if err != nil {
		return "", "", err
	}
	defer resp.RawBody().Close()
	var payload struct {
		Success bool
		Result  struct{ UploadURL string }
	}
	if !resp.IsSuccess() || json.NewDecoder(io.LimitReader(resp.RawBody(), 1<<20)).Decode(&payload) != nil || !payload.Success || payload.Result.UploadURL == "" {
		return "", "", errors.New("Images direct upload unavailable")
	}
	return payload.Result.UploadURL, name, nil
}
