package videoupload

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"

	"github.com/go-resty/resty/v2"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/api"
)

var (
	errUploadUnavailable = errors.New("stream upload location unavailable")
	ErrInvalidByteCount  = errors.New("upload byte count must be positive")
)

type Stream struct {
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

func New(s Settings, borrowed *http.Client) *Stream {
	return NewWithGate(s, borrowed, nil)
}

func NewWithGate(s Settings, borrowed *http.Client, gate dependency.Gate) *Stream {
	adapter := &Stream{Settings: s, borrowed: borrowed, gate: gate}
	if borrowed == nil || s.Endpoint == "" {
		return adapter
	}
	adapter.boundEndpoint = s.Endpoint
	bound, err := transport.SameOriginClient(borrowed, s.Endpoint)
	if err != nil {
		adapter.boundErr = &config.FieldError{Field: "VIDEO_UPLOAD_ENDPOINT"}
		return adapter
	}
	adapter.boundHTTP = resty.NewWithClient(bound)
	return adapter
}

func (s *Stream) WithRuntimeCfg(reader runtimecfg.Reader) *Stream {
	s.reader = reader
	if reader == nil {
		return s
	}
	_, s.liveSnap = reader.(runtimecfg.SnapshotProvider)
	s.snap = runtimecfg.NewSnapshot(reader, Namespace, s.Settings.Dynamic())
	return s
}

func (s *Stream) currentSettings(ctx context.Context) Settings {
	if s.snap != nil && s.liveSnap {
		return applyDynamic(s.Settings, s.snap.Get())
	}
	if s.reader != nil {
		if loaded, _, err := runtimecfg.Load(ctx, s.reader, Namespace, s.Settings.Dynamic()); err == nil {
			return applyDynamic(s.Settings, loaded)
		}
	}
	return s.Settings
}

func (s *Stream) resolveClient(endpoint string) (*resty.Client, error) {
	if s.borrowed == nil || endpoint == "" {
		return nil, nil
	}
	s.httpMu.Lock()
	defer s.httpMu.Unlock()
	if s.boundEndpoint == endpoint && (s.boundHTTP != nil || s.boundErr != nil) {
		return s.boundHTTP, s.boundErr
	}
	bound, err := transport.SameOriginClient(s.borrowed, endpoint)
	s.boundEndpoint = endpoint
	if err != nil {
		s.boundHTTP = nil
		s.boundErr = &config.FieldError{Field: "VIDEO_UPLOAD_ENDPOINT"}
		return nil, s.boundErr
	}
	s.boundHTTP = resty.NewWithClient(bound)
	s.boundErr = nil
	return s.boundHTTP, nil
}

func (s *Stream) Reserve(ctx context.Context, in api.VideoUploadRequest) (api.VideoUploadGrant, error) {
	if in.ByteCount == nil || *in.ByteCount <= 0 {
		return api.VideoUploadGrant{}, ErrInvalidByteCount
	}
	length := strconv.FormatInt(*in.ByteCount, 10)
	location, err := s.create(ctx, length, in.Metadata)
	return api.VideoUploadGrant{Destination: location}, err
}

func (s *Stream) create(ctx context.Context, length, metadata string) (location string, operationErr error) {
	cfg := s.currentSettings(ctx)
	if cfg.Endpoint == "" || cfg.Token == "" {
		return "", errors.New("stream configuration is incomplete")
	}
	rc, cfgErr := s.resolveClient(cfg.Endpoint)
	if cfgErr != nil {
		return "", cfgErr
	}
	if rc == nil {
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
	req := rc.R().SetContext(ctx).SetAuthToken(cfg.Token).SetDoNotParseResponse(true)
	resp, err := req.SetContentLength(true).SetHeaders(map[string]string{
		"Tus-Resumable": "1.0.0", "Upload-Length": length, "Upload-Metadata": metadata,
	}).Post(cfg.Endpoint)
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
