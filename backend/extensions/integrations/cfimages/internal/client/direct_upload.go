package client

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"io"
	"net/http"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/cfimages/internal/naming"
)

var errUploadUnavailable = errors.New("Images direct upload unavailable")

type Images struct {
	Settings
	clock     clock.Source
	random    io.Reader
	http      *resty.Client
	gate      dependency.Gate
	configErr error
}

func New(s Settings, borrowed *http.Client) *Images {
	return NewWithGate(s, borrowed, nil)
}

func NewWithGate(s Settings, borrowed *http.Client, gate dependency.Gate) *Images {
	return NewWithSources(s, borrowed, gate, nil, nil)
}
func NewWithSources(s Settings, borrowed *http.Client, gate dependency.Gate, source clock.Source, random io.Reader) *Images {
	adapter := &Images{Settings: s, gate: gate, clock: source, random: entropy.Reader(random)}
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

func (images *Images) AvatarUpload(ctx context.Context, uid int64) (string, string, error) {
	return images.directUpload(ctx, naming.Avatar(uid))
}

func (images *Images) VideoCover(ctx context.Context, uid int64) (string, string, error) {
	return images.directUpload(ctx, naming.VideoCover(uid))
}

func (images *Images) GroupCover(ctx context.Context, uuid string) (string, string, error) {
	return images.directUpload(ctx, naming.GroupCover(uuid))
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

// PlanImage allocates the stable provider name before a reservation is written.
func (images *Images) PlanImage(ctx context.Context, purpose, owner string) (string, time.Time, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	if err := images.configured(); err != nil {
		return "", time.Time{}, time.Time{}, err
	}
	prefix := ""
	switch purpose {
	case "avatar", "video-cover":
		prefix = purpose + "-" + owner
	case "group-cover":
		prefix = naming.GroupCover(owner)
	default:
		return "", time.Time{}, time.Time{}, errUploadUnavailable
	}
	return images.plan(prefix)
}
func (images *Images) plan(prefix string) (string, time.Time, time.Time, error) {
	now := clock.Now(images.clock).UTC()
	name, err := naming.Name(prefix, now, images.random)
	if err != nil {
		return "", time.Time{}, time.Time{}, errUploadUnavailable
	}
	return name, now, now.Add(660 * time.Second), nil
}

func (images *Images) SignImage(ctx context.Context, name string, expires time.Time) (string, error) {
	url, _, err := images.issue(ctx, func() (string, time.Time, error) { return name, expires, nil })
	return url, err
}
func (images *Images) directUpload(ctx context.Context, prefix string) (string, string, error) {
	return images.issue(ctx, func() (string, time.Time, error) {
		name, _, expires, err := images.plan(prefix)
		return name, expires, err
	})
}
func (images *Images) issue(ctx context.Context, prepare func() (string, time.Time, error)) (uploadURL, filename string, operationErr error) {
	if err := images.configured(); err != nil {
		return "", "", err
	}
	parent := ctx
	ctx, finish, err := dependency.Begin(ctx, images.gate)
	if err != nil {
		return "", "", err
	}
	sent := false
	defer func() {
		finish(sent && operationErr != nil && parent.Err() == nil && !errors.Is(operationErr, context.Canceled))
	}()
	name, expires, err := prepare()
	if err != nil {
		return "", "", err
	}
	sent = true
	url, err := images.authorize(ctx, name, expires)
	if err != nil {
		return "", "", err
	}
	return url, name, nil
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

func (images *Images) IssueImage(ctx context.Context, ticket media.ImageTicket) (string, error) {
	return images.SignImage(ctx, ticket.AssetName, ticket.ExpiresAt)
}
