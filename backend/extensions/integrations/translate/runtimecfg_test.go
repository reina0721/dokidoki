package translate_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/infra/translate"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	translateext "github.com/reina0721/dokidoki/backend/extensions/integrations/translate"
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
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"こんにちは"}}]}`))
	}))
	defer srv.Close()

	cfg, err := translateext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	tr, err := translateext.Bind(translateext.Inputs{
		Settings:   cfg,
		SafeClient: srv.Client(),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.translate" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	var apiKeySensitive bool
	for _, f := range schemas.specs[0].Fields {
		if f.Key == "api_key" && f.Sensitive && f.HotReload {
			apiKeySensitive = true
		}
	}
	if !apiKeySensitive {
		t.Fatal("expected api_key to be Sensitive and HotReload")
	}

	res, err := tr.Translate(t.Context(), translate.Request{Text: "Hello", TargetLang: "ja"})
	if err != nil || res.Provider != "sandbox" {
		t.Fatalf("default sandbox Translate = (%+v, %v)", res, err)
	}

	rcfg.snapshot("integrations.translate").push(map[string]any{
		"driver":          "openai_compat",
		"endpoint":        srv.URL,
		"api_key":         "sk-translate-live",
		"model":           "gpt-4o-mini",
		"timeout_seconds": 10,
	})
	res, err = tr.Translate(t.Context(), translate.Request{Text: "Hello", TargetLang: "ja"})
	if err != nil || res.Provider != "openai_compat" || res.TranslatedText != "こんにちは" || gotAuth != "Bearer sk-translate-live" {
		t.Fatalf("hot-reloaded Translate = (%+v, %v), auth=%q", res, err, gotAuth)
	}
}
