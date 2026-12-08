package webpush_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	webpushext "github.com/reina0721/dokidoki/backend/extensions/integrations/webpush"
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

	cfg, err := webpushext.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	s, err := webpushext.Bind(webpushext.Inputs{
		Settings:   cfg,
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.webpush" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	sensitiveKeys := map[string]bool{}
	for _, f := range schemas.specs[0].Fields {
		if f.Sensitive {
			sensitiveKeys[f.Key] = true
			if !f.HotReload {
				t.Fatalf("sensitive field %q must be HotReload", f.Key)
			}
		}
	}
	for _, reqKey := range []string{"vapid_private_key", "apns_auth_key_pem", "fcm_private_key_pem"} {
		if !sensitiveKeys[reqKey] {
			t.Fatalf("expected %q to be marked Sensitive", reqKey)
		}
	}

	if s.Channels().WebPush || s.VAPIDPublicKey() != "" {
		t.Fatalf("expected disabled webpush initially")
	}

	rcfg.snapshot("integrations.webpush").push(map[string]any{
		"vapid_public_key":  "BPubKeyLive123",
		"vapid_private_key": "PrivKeySecret123",
		"vapid_subject":     "mailto:ops@example.test",
	})
	if !s.Channels().WebPush || s.VAPIDPublicKey() != "BPubKeyLive123" {
		t.Fatalf("expected live hot-reloaded VAPID channel, got channels=%+v key=%q", s.Channels(), s.VAPIDPublicKey())
	}

	rcfg.snapshot("integrations.webpush").push(map[string]any{
		"vapid_public_key":  "",
		"vapid_private_key": "",
	})
	if s.Channels().WebPush || s.VAPIDPublicKey() != "" {
		t.Fatalf("expected webpush disabled after clearing via Console")
	}
}
