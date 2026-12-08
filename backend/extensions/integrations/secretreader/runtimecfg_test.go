package secretreader_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/secrets"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/secretreader"
	"github.com/reina0721/dokidoki/backend/tools/extcatalog/manifestfile"
)

type liveRawSnapshot struct {
	mu       sync.RWMutex
	raw      []byte
	version  int64
	watchers []func([]byte, int64)
}

func (s *liveRawSnapshot) Raw() ([]byte, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.raw, s.version
}

func (s *liveRawSnapshot) WatchRaw(fn func([]byte, int64)) func() {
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

func (s *liveRawSnapshot) push(v any) {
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

type fakeRuntimeCfg struct {
	mu    sync.Mutex
	snaps map[string]*liveRawSnapshot
}

func newFakeRuntimeCfg() *fakeRuntimeCfg {
	return &fakeRuntimeCfg{snaps: map[string]*liveRawSnapshot{}}
}

func (f *fakeRuntimeCfg) snapshot(ns string) *liveRawSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.snaps[ns]; ok {
		return s
	}
	s := &liveRawSnapshot{}
	f.snaps[ns] = s
	return s
}

func (f *fakeRuntimeCfg) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	raw, ver := f.snapshot(ns).Raw()
	return raw, ver, len(raw) > 0, nil
}

func (f *fakeRuntimeCfg) SubscribeNamespace(ns string) runtimecfg.RawSnapshot {
	return f.snapshot(ns)
}

type schemaRecorder struct{ specs []runtimecfg.SchemaSpec }

func (r *schemaRecorder) AddSchema(spec runtimecfg.SchemaSpec) error {
	r.specs = append(r.specs, spec)
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestZeroConfigSchemaAndLiveHotReload(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings: %v", err)
	}

	var gotAuth string
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotAuth = r.Header.Get("Authorization")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(`{"SecretString":"live-secret-val"}`)),
			Request:    r,
		}, nil
	})}

	cfg, err := secretreader.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	reader, err := secretreader.Bind(secretreader.Inputs{
		Settings:   cfg,
		Client:     httpClient,
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.secretreader" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	var keySensitive bool
	for _, f := range schemas.specs[0].Fields {
		if f.Key == "access_key" && f.Sensitive && f.HotReload {
			keySensitive = true
		}
	}
	if !keySensitive {
		t.Fatal("expected access_key to be Sensitive and HotReload")
	}
	if reader.Configured() {
		t.Fatal("expected unconfigured reader with empty env")
	}

	rcfg.snapshot("integrations.secretreader").push(map[string]any{
		"region":     "ap-northeast-1",
		"access_id":  "AKIA-LIVE-TEST",
		"access_key": "live-aws-secret",
		"resource_bindings": map[string]string{
			"app.signing": "prod/signing-key",
		},
	})
	if !reader.Configured() {
		t.Fatal("expected Configured() == true after live hot-reload")
	}
	res, err := reader.ReadResource(t.Context(), "app.signing")
	if err != nil || res.State != secrets.Present || res.Value != "live-secret-val" || !strings.Contains(gotAuth, "Credential=AKIA-LIVE-TEST/") {
		t.Fatalf("ReadResource after hot-reload = (%+v, %v), auth=%q", res, err, gotAuth)
	}
}
