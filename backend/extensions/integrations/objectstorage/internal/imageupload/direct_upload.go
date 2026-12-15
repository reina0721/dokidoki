package imageupload

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

var errUploadUnavailable = errors.New("Images direct upload unavailable")

type Images struct {
	Settings
	borrowed *http.Client
	gate     dependency.Gate
	reader   runtimecfg.Reader
	snap     runtimecfg.Snapshot[DynamicSettings]
	liveSnap bool

	httpMu        sync.Mutex
	boundEndpoint string
	boundHTTP     *resty.Client
	boundErr      error
}

func New(s Settings, borrowed *http.Client) *Images {
	return NewWithGate(s, borrowed, nil)
}

func NewWithGate(s Settings, borrowed *http.Client, gate dependency.Gate) *Images {
	adapter := &Images{Settings: s, borrowed: borrowed, gate: gate}
	if borrowed == nil || s.Endpoint == "" {
		return adapter
	}
	adapter.boundEndpoint = s.Endpoint
	bound, err := transport.SameOriginClient(borrowed, s.Endpoint)
	if err != nil {
		adapter.boundErr = &config.FieldError{Field: "IMAGE_UPLOAD_ENDPOINT"}
		return adapter
	}
	adapter.boundHTTP = resty.NewWithClient(bound)
	return adapter
}

func (images *Images) WithRuntimeCfg(reader runtimecfg.Reader) *Images {
	images.reader = reader
	if reader == nil {
		return images
	}
	_, images.liveSnap = reader.(runtimecfg.SnapshotProvider)
	images.snap = runtimecfg.NewSnapshot(reader, Namespace, images.Settings.Dynamic())
	return images
}

func (images *Images) currentSettings(ctx context.Context) Settings {
	if images.snap != nil && images.liveSnap {
		return applyDynamic(images.Settings, images.snap.Get())
	}
	if images.reader != nil {
		if loaded, _, err := runtimecfg.Load(ctx, images.reader, Namespace, images.Settings.Dynamic()); err == nil {
			return applyDynamic(images.Settings, loaded)
		}
	}
	return images.Settings
}

func (images *Images) resolveClient(endpoint string) (*resty.Client, error) {
	if images.borrowed == nil || endpoint == "" {
		return nil, nil
	}
	images.httpMu.Lock()
	defer images.httpMu.Unlock()
	if images.boundEndpoint == endpoint && (images.boundHTTP != nil || images.boundErr != nil) {
		return images.boundHTTP, images.boundErr
	}
	bound, err := transport.SameOriginClient(images.borrowed, endpoint)
	images.boundEndpoint = endpoint
	if err != nil {
		images.boundHTTP = nil
		images.boundErr = &config.FieldError{Field: "IMAGE_UPLOAD_ENDPOINT"}
		return nil, images.boundErr
	}
	images.boundHTTP = resty.NewWithClient(bound)
	images.boundErr = nil
	return images.boundHTTP, nil
}

func (images *Images) configured(ctx context.Context) (Settings, *resty.Client, error) {
	cfg := images.currentSettings(ctx)
	if cfg.Endpoint == "" || cfg.Token == "" {
		return cfg, nil, errors.New("Images configuration is incomplete")
	}
	rc, cfgErr := images.resolveClient(cfg.Endpoint)
	if cfgErr != nil {
		return cfg, nil, cfgErr
	}
	if rc == nil {
		return cfg, nil, errors.New("upload HTTP client is not configured")
	}
	return cfg, rc, nil
}

// CheckImage verifies local prerequisites before the domain records its reservation.
func (images *Images) CheckImage(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, _, err := images.configured(ctx)
	return err
}

func (images *Images) SignImage(ctx context.Context, name string, expires time.Time) (destination string, operationErr error) {
	cfg, rc, err := images.configured(ctx)
	if err != nil {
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
	return images.authorize(ctx, cfg, rc, name, expires)
}

func (images *Images) authorize(ctx context.Context, cfg Settings, rc *resty.Client, name string, expires time.Time) (string, error) {
	req := rc.R().SetContext(ctx).SetAuthToken(cfg.Token).SetDoNotParseResponse(true)
	resp, err := req.SetMultipartFormData(map[string]string{
		"id": name, "expiry": expires.UTC().Format(time.RFC3339),
	}).Post(cfg.Endpoint)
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
