package objectstorage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/api"
	"github.com/reina0721/dokidoki/backend/tests/support/credentialtest"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type uploadSection struct {
	keys   []string
	values map[string]string
}

func (s *uploadSection) Lookup(key string) (string, bool) {
	s.keys = append(s.keys, key)
	value, ok := s.values[key]
	return value, ok
}

type uploadReservationGate struct {
	channel string
	begin   int
	result  []bool
	reject  bool
}

func (g *uploadReservationGate) Open(d dependency.Descriptor, _ dependency.Policy) (dependency.Gate, error) {
	g.channel = d.Purpose
	return g, nil
}

func (g *uploadReservationGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.begin++
	if g.reject {
		return nil, nil, errors.New("channel unavailable")
	}
	return ctx, func(failed bool) { g.result = append(g.result, failed) }, nil
}

type uploadLiveRawSnapshot struct {
	mu       sync.RWMutex
	raw      []byte
	version  int64
	watchers []func([]byte, int64)
}

func (s *uploadLiveRawSnapshot) Raw() ([]byte, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.raw, s.version
}

func (s *uploadLiveRawSnapshot) WatchRaw(fn func([]byte, int64)) func() {
	s.mu.Lock()
	idx := len(s.watchers)
	s.watchers = append(s.watchers, fn)
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		s.watchers[idx] = nil
		s.mu.Unlock()
	}
}

func (s *uploadLiveRawSnapshot) push(v any) {
	raw, _ := json.Marshal(v)
	s.mu.Lock()
	s.version++
	s.raw = raw
	ver := s.version
	ws := make([]func([]byte, int64), len(s.watchers))
	copy(ws, s.watchers)
	s.mu.Unlock()
	for _, fn := range ws {
		if fn != nil {
			fn(raw, ver)
		}
	}
}

type uploadFakeRuntimeCfg struct {
	mu    sync.Mutex
	snaps map[string]*uploadLiveRawSnapshot
}

func newUploadFakeRuntimeCfg() *uploadFakeRuntimeCfg {
	return &uploadFakeRuntimeCfg{snaps: map[string]*uploadLiveRawSnapshot{}}
}

func (f *uploadFakeRuntimeCfg) snapshot(ns string) *uploadLiveRawSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.snaps[ns]; ok {
		return s
	}
	s := &uploadLiveRawSnapshot{}
	f.snaps[ns] = s
	return s
}

func (f *uploadFakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	raw, ver := f.snapshot(ns).Raw()
	return raw, ver, len(raw) > 0, nil
}

func (f *uploadFakeRuntimeCfg) SubscribeNamespace(ns string) runtimecfg.RawSnapshot {
	return f.snapshot(ns)
}

type uploadSchemaRecorder struct{ specs []runtimecfg.SchemaSpec }

func (r *uploadSchemaRecorder) AddSchema(spec runtimecfg.SchemaSpec) error {
	r.specs = append(r.specs, spec)
	return nil
}

func TestImageUploadSettingsAndBorrowedClient(t *testing.T) {
	keys := []string{"IMAGE_UPLOAD_ENDPOINT", "IMAGE_UPLOAD_BEARER_TOKEN", "IMAGE_SIGNING_DEPENDENCY_POLICY"}
	for _, v := range []map[string]string{nil, {keys[0]: "https://stream.test"}, {keys[1]: " "}, {keys[0]: "  endpoint ", keys[1]: "  token "}} {
		s := &uploadSection{values: v}
		cfg, err := objectstorage.LoadImageUpload(t.Context(), s)
		if err != nil || !slices.Equal(s.keys, keys) || cfg.Endpoint != v[keys[0]] || cfg.Token != v[keys[1]] {
			t.Fatalf("settings or lookups changed: %v, keys %v", err, s.keys)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := objectstorage.LoadImageUpload(ctx, &uploadSection{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	borrowed := &http.Client{}
	if _, err := objectstorage.BindImageUpload(objectstorage.ImageUploadInputs{Settings: objectstorage.ImageUploadSettings{}, Client: borrowed}); err != nil {
		t.Fatal(err)
	}
	if borrowed.Transport != nil || borrowed.Timeout != 0 || borrowed.Jar != nil || borrowed.CheckRedirect != nil {
		t.Fatal("registration modified caller's client")
	}
}

func TestVideoUploadSettingsAndBorrowedClient(t *testing.T) {
	keys := []string{"VIDEO_UPLOAD_ENDPOINT", "VIDEO_UPLOAD_BEARER_TOKEN", "VIDEO_UPLOAD_DEPENDENCY_POLICY"}
	for _, v := range []map[string]string{nil, {keys[0]: "https://stream.test"}, {keys[1]: " "}, {keys[0]: "  endpoint ", keys[1]: "  token "}} {
		s := &uploadSection{values: v}
		cfg, err := objectstorage.LoadVideoUpload(t.Context(), s)
		if err != nil || !slices.Equal(s.keys, keys) || cfg.Endpoint != v[keys[0]] || cfg.Token != v[keys[1]] {
			t.Fatalf("settings or lookups changed: %v, keys %v", err, s.keys)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := objectstorage.LoadVideoUpload(ctx, &uploadSection{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	borrowed := &http.Client{}
	if _, err := objectstorage.BindVideoUpload(objectstorage.VideoUploadInputs{Settings: objectstorage.VideoUploadSettings{}, Client: borrowed}); err != nil {
		t.Fatal(err)
	}
	if borrowed.Transport != nil || borrowed.Timeout != 0 || borrowed.Jar != nil || borrowed.CheckRedirect != nil {
		t.Fatal("registration modified caller's client")
	}
}

func TestImageUploadReservationOriginAndRotation(t *testing.T) {
	reserve := func(endpoint string, borrowed *http.Client, gates dependency.Factory) func(context.Context) (string, error) {
		signer, err := objectstorage.BindImageUpload(objectstorage.ImageUploadInputs{
			Settings: objectstorage.ImageUploadSettings{Endpoint: endpoint, Token: "fixture"},
			Client:   borrowed,
			Gates:    gates,
		})
		if err != nil {
			t.Fatal(err)
		}
		return func(ctx context.Context) (string, error) {
			return signer.SignImage(ctx, "opaque", time.Now().Add(time.Minute))
		}
	}

	var calls, foreign, redirects atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign.Add(1) }))
	defer dest.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("provider missing its credential")
		}
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/complete", http.StatusFound)
		case "/cross":
			http.Redirect(w, r, dest.URL+"/private-redirect", http.StatusFound)
		case "/complete":
			io.WriteString(w, "{\"success\":true,\"result\":{\"uploadURL\":\"https://uploads.example.test/reservation\"}}")
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer provider.Close()
	borrowed := provider.Client()
	borrowed.CheckRedirect = func(*http.Request, []*http.Request) error { redirects.Add(1); return nil }
	gate := new(uploadReservationGate)
	const wantURL = "https://uploads.example.test/reservation"
	for _, tc := range []struct {
		path     string
		failed   bool
		attempts int32
	}{{"/same", false, 2}, {"/cross", true, 1}, {"/failed", true, 1}} {
		initial := calls.Load()
		before := gate.begin
		run := reserve(provider.URL+tc.path+"?private-query=1", borrowed, gate)
		result, err := run(t.Context())
		if calls.Load()-initial != tc.attempts || gate.channel != "image.sign" || gate.begin != before+1 || len(gate.result) != gate.begin || gate.result[len(gate.result)-1] != tc.failed {
			t.Fatal("wrong logical operation count", calls.Load()-initial, gate)
		}
		if tc.failed {
			if err == nil || strings.Contains(err.Error(), "private") || result != "" {
				t.Fatal("unhandled/unsafe upstream error", result, err)
			}
		} else if err != nil || result != wantURL {
			t.Fatal("valid client upload destination changed", result, err)
		}
	}
	if foreign.Load() != 0 || redirects.Load() != 1 {
		t.Fatal("redirect reached a foreign host or caller callback", foreign.Load(), redirects.Load())
	}

	invalidGate := new(uploadReservationGate)
	runInvalid := reserve("https://user:private@example.test/x", &http.Client{}, invalidGate)
	_, err := runInvalid(t.Context())
	var field *configport.FieldError
	if !errors.As(err, &field) || field.Field != "IMAGE_UPLOAD_ENDPOINT" || strings.Contains(err.Error(), "private") || invalidGate.begin != 0 {
		t.Fatal("configuration error escaped or reached provider", err, invalidGate)
	}

	window := credentialtest.New()
	var total, accepted atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		token, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer || r.Method != "POST" || r.URL.Path != "/images" || !window.Accept(token) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		accepted.Add(1)
		fmt.Fprint(w, `{"success":true,"result":{"uploadURL":"https://upload.example.test/image"}}`)
	}))
	defer srv.Close()
	bind := func(token string) func() error {
		v, err := objectstorage.BindImageUpload(objectstorage.ImageUploadInputs{
			Settings: objectstorage.ImageUploadSettings{Endpoint: srv.URL + "/images", Token: token},
			Client:   srv.Client(),
		})
		if err != nil {
			t.Fatal("fixture registration failed")
		}
		return func() error { _, err := v.SignImage(t.Context(), "object", time.Now().Add(time.Minute)); return err }
	}
	window.Exercise(t, bind(window.Old), bind(window.New))
	if total.Load() != 6 || accepted.Load() != 4 {
		t.Fatalf("calls=%d issued=%d", total.Load(), accepted.Load())
	}
}

func TestVideoUploadReservationOriginAndRotation(t *testing.T) {
	reserve := func(endpoint string, borrowed *http.Client, channels dependency.Factory) func(context.Context) (string, error) {
		creator, err := objectstorage.BindVideoUpload(objectstorage.VideoUploadInputs{
			Settings: objectstorage.VideoUploadSettings{Endpoint: endpoint, Token: "fixture"},
			Client:   borrowed,
			Gates:    channels,
		})
		if err != nil {
			t.Fatal(err)
		}
		return func(ctx context.Context) (string, error) {
			grant, err := creator.Reserve(ctx, api.VideoUploadRequest{ByteCount: new(int64(7))})
			return grant.Destination, err
		}
	}

	var calls, foreign, redirects atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { foreign.Add(1) }))
	defer dest.Close()
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("provider missing its credential")
		}
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/complete", http.StatusFound)
		case "/cross":
			http.Redirect(w, r, dest.URL+"/private-redirect", http.StatusFound)
		case "/complete":
			w.Header().Set("Location", "https://uploads.example.test/reservation")
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer provider.Close()
	borrowed := provider.Client()
	borrowed.CheckRedirect = func(*http.Request, []*http.Request) error { redirects.Add(1); return nil }
	gate := new(uploadReservationGate)
	const wantURL = "https://uploads.example.test/reservation"
	for _, tc := range []struct {
		path     string
		failed   bool
		attempts int32
	}{{"/same", false, 2}, {"/cross", true, 1}, {"/failed", true, 1}} {
		initial := calls.Load()
		before := gate.begin
		run := reserve(provider.URL+tc.path+"?private-query=1", borrowed, gate)
		result, err := run(t.Context())
		if calls.Load()-initial != tc.attempts || gate.channel != "video.upload" || gate.begin != before+1 || len(gate.result) != gate.begin || gate.result[len(gate.result)-1] != tc.failed {
			t.Fatal("wrong logical operation count", calls.Load()-initial, gate)
		}
		if tc.failed {
			if err == nil || strings.Contains(err.Error(), "private") || result != "" {
				t.Fatal("unhandled/unsafe upstream error", result, err)
			}
		} else if err != nil || result != wantURL {
			t.Fatal("valid client upload destination changed", result, err)
		}
	}
	if foreign.Load() != 0 || redirects.Load() != 1 {
		t.Fatal("redirect reached a foreign host or caller callback", foreign.Load(), redirects.Load())
	}

	invalidGate := new(uploadReservationGate)
	runInvalid := reserve("https://user:private@example.test/x", &http.Client{}, invalidGate)
	_, err := runInvalid(t.Context())
	var field *configport.FieldError
	if !errors.As(err, &field) || field.Field != "VIDEO_UPLOAD_ENDPOINT" || strings.Contains(err.Error(), "private") || invalidGate.begin != 0 {
		t.Fatal("configuration error escaped or reached provider", err, invalidGate)
	}

	window := credentialtest.New()
	var total, accepted atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		token, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer || r.Method != "POST" || r.URL.Path != "/stream" || !window.Accept(token) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		accepted.Add(1)
		w.Header().Set("Location", "https://upload.example.test/stream")
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()
	bind := func(token string) func() error {
		v, err := objectstorage.BindVideoUpload(objectstorage.VideoUploadInputs{
			Settings: objectstorage.VideoUploadSettings{Endpoint: srv.URL + "/stream", Token: token},
			Client:   srv.Client(),
		})
		if err != nil {
			t.Fatal("fixture registration failed")
		}
		return func() error {
			_, err := v.Reserve(t.Context(), api.VideoUploadRequest{ByteCount: new(int64(12))})
			return err
		}
	}
	window.Exercise(t, bind(window.Old), bind(window.New))
	if total.Load() != 6 || accepted.Load() != 4 {
		t.Fatalf("calls=%d issued=%d", total.Load(), accepted.Load())
	}
}

func TestMediaUploadManifestSchemasAndHotReload(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if len(m.Units) != 3 {
		t.Fatalf("expected 3 units in objectstorage manifest, got %d", len(m.Units))
	}
	for _, u := range m.Units {
		if err := u.ValidateBindings(m.Format); err != nil {
			t.Fatalf("ValidateBindings(%s): %v", u.ID, err)
		}
	}

	var gotImgAuth, gotVidAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img":
			gotImgAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"result":{"uploadURL":"https://upload.example.test/img/1"}}`))
		case "/vid":
			gotVidAuth = r.Header.Get("Authorization")
			w.Header().Set("Location", "https://upload.example.test/tus/1")
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer srv.Close()

	rcfg := newUploadFakeRuntimeCfg()
	schemas := &uploadSchemaRecorder{}

	imgCfg, err := objectstorage.LoadImageUpload(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("LoadImageUpload: %v", err)
	}
	signer, err := objectstorage.BindImageUpload(objectstorage.ImageUploadInputs{
		Settings:   imgCfg,
		Client:     srv.Client(),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("BindImageUpload: %v", err)
	}

	vidCfg, err := objectstorage.LoadVideoUpload(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("LoadVideoUpload: %v", err)
	}
	reservations, err := objectstorage.BindVideoUpload(objectstorage.VideoUploadInputs{
		Settings:   vidCfg,
		Client:     srv.Client(),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("BindVideoUpload: %v", err)
	}

	if len(schemas.specs) != 2 || schemas.specs[0].Namespace != "integrations.imageupload" || schemas.specs[1].Namespace != "integrations.videoupload" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}

	rcfg.snapshot("integrations.imageupload").push(map[string]any{
		"endpoint":     srv.URL + "/img",
		"bearer_token": "live-img-token",
	})
	dest, err := signer.SignImage(t.Context(), "avatar-1", time.Now().Add(time.Minute))
	if err != nil || dest != "https://upload.example.test/img/1" || gotImgAuth != "Bearer live-img-token" {
		t.Fatalf("SignImage after hot-reload = (%q, %v), auth=%q", dest, err, gotImgAuth)
	}

	rcfg.snapshot("integrations.videoupload").push(map[string]any{
		"endpoint":     srv.URL + "/vid",
		"bearer_token": "live-vid-token",
	})
	size := int64(1024)
	grant, err := reservations.Reserve(t.Context(), api.VideoUploadRequest{ByteCount: &size, Metadata: "name dGVzdA=="})
	if err != nil || grant.Destination != "https://upload.example.test/tus/1" || gotVidAuth != "Bearer live-vid-token" {
		t.Fatalf("Reserve after hot-reload = (%+v, %v), auth=%q", grant, err, gotVidAuth)
	}
}
