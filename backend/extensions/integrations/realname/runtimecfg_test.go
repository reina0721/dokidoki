package realname_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	realnamecontract "github.com/reina0721/dokidoki/backend/contracts/infra/realname"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	realnameext "github.com/reina0721/dokidoki/backend/extensions/integrations/realname"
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

func TestZeroConfigSchemaAndLiveHotReload(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings: %v", err)
	}

	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"verified":true,"adult":true,"birthYearMonth":"1998-05","providerRef":"live-ref-1"}`))
	}))
	defer srv.Close()

	cfg, err := realnameext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	p, err := realnameext.Bind(realnameext.Inputs{
		Settings:   cfg,
		Client:     srv.Client(),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.realname" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	var keySensitive bool
	for _, f := range schemas.specs[0].Fields {
		if f.Key == "api_key" && f.Sensitive && f.HotReload {
			keySensitive = true
		}
	}
	if !keySensitive {
		t.Fatal("expected api_key to be Sensitive and HotReload")
	}

	req := realnamecontract.Request{FullName: "Alice", DocumentType: "passport", DocumentNumber: "E12345678"}
	if _, err := p.Verify(t.Context(), req); !errors.Is(err, realnamecontract.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable in default disabled mode, got %v", err)
	}

	rcfg.snapshot("integrations.realname").push(map[string]any{"mode": "sandbox"})
	res, err := p.Verify(t.Context(), req)
	if err != nil || !res.Verified || !res.Adult {
		t.Fatalf("sandbox hot-reload Verify = (%+v, %v)", res, err)
	}

	rcfg.snapshot("integrations.realname").push(map[string]any{
		"mode":     "http",
		"endpoint": srv.URL,
		"api_key":  "sk-realname-live",
	})
	res, err = p.Verify(t.Context(), req)
	if err != nil || !res.Verified || res.ProviderRef != "live-ref-1" || gotAuth != "Bearer sk-realname-live" {
		t.Fatalf("http hot-reload Verify = (%+v, %v), auth=%q", res, err, gotAuth)
	}
}
