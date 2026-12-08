package speechasr_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/speechasr"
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
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/vtt")
		_, _ = w.Write([]byte("WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nLive ASR line.\n"))
	}))
	defer srv.Close()

	cfg, err := speechasr.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	tr, err := speechasr.Bind(speechasr.Inputs{
		Settings:   cfg,
		Client:     srv.Client(),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.speechasr" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	var keySensitive bool
	for _, f := range schemas.specs[0].Fields {
		if f.Key == "http_api_key" && f.Sensitive && f.HotReload {
			keySensitive = true
		}
	}
	if !keySensitive {
		t.Fatal("expected http_api_key to be Sensitive and HotReload")
	}

	if _, err := tr.Transcribe(t.Context(), asr.Request{}); !errors.Is(err, asr.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable in disabled default mode, got %v", err)
	}

	rcfg.snapshot("integrations.speechasr").push(map[string]any{"driver": "sandbox"})
	res, err := tr.Transcribe(t.Context(), asr.Request{LanguageHint: "ja"})
	if err != nil || res.Language != "ja" || len(res.Cues) == 0 {
		t.Fatalf("sandbox hot-reload failed: (%+v, %v)", res, err)
	}

	audioPath := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(audioPath, []byte("RIFFfakewav"), 0o600); err != nil {
		t.Fatalf("write temp audio: %v", err)
	}
	rcfg.snapshot("integrations.speechasr").push(map[string]any{
		"driver":        "http",
		"http_endpoint": srv.URL,
		"http_api_key":  "sk-asr-live",
		"model":         "whisper-1",
	})
	res, err = tr.Transcribe(t.Context(), asr.Request{AudioPath: audioPath, LanguageHint: "en"})
	if err != nil || len(res.Cues) != 1 || gotAuth != "Bearer sk-asr-live" {
		t.Fatalf("http hot-reload failed: (%+v, %v), auth=%q", res, err, gotAuth)
	}
}
