package maildelivery_test

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/maildelivery"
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

func (f *fakeRuntimeCfg) Push(ns string, v any) {
	f.snapshot(ns).push(v)
}

type schemaRecorder struct {
	specs []runtimecfg.SchemaSpec
}

func (r *schemaRecorder) AddSchema(spec runtimecfg.SchemaSpec) error {
	r.specs = append(r.specs, spec)
	return nil
}

func TestZeroConfigBootSchemaAndLiveHotReload(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	if err := m.Units[0].ValidateBindings(m.Format); err != nil {
		t.Fatalf("ValidateBindings: %v", err)
	}

	cfg, err := maildelivery.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty config: %v", err)
	}

	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	sender, err := maildelivery.BindChannels(maildelivery.Inputs{
		Settings:   cfg,
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("BindChannels: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.maildelivery" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	var foundPassword bool
	for _, f := range schemas.specs[0].Fields {
		if f.Key == "password" {
			foundPassword = true
			if !f.Sensitive || !f.HotReload {
				t.Fatalf("password field must be Sensitive and HotReload: %+v", f)
			}
		}
	}
	if !foundPassword {
		t.Fatal("missing password field in schema")
	}

	// Dormant before Console configuration.
	if _, err := sender.Deliver(t.Context(), maildelivery.Message{
		Recipient: "user@example.test",
		Subject:   "Hello",
		Text:      "Body",
	}); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("expected incomplete SMTP error before override, got %v", err)
	}

	// Start a local TCP listener that immediately accepts and closes so Deliver proves it dialed the hot-reloaded address.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() {
		_ = ln.Close() // Local test listener is closed at test end after verifying dial target.
	}()
	dialed := make(chan struct{}, 1)
	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr == nil {
			dialed <- struct{}{}
			_ = conn.Close() // Test server immediately closes connection after recording dial attempt.
		}
	}()
	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("SplitHostPort: %v", err)
	}

	rcfg.Push("integrations.maildelivery", map[string]any{
		"host":     host,
		"port":     port,
		"username": "live-user",
		"password": "live-secret-password",
		"from":     "noreply@example.test",
	})

	_, deliverErr := sender.Deliver(t.Context(), maildelivery.Message{
		Recipient: "user@example.test",
		Subject:   "Hello",
		Text:      "Body",
	})
	if deliverErr == nil || strings.Contains(deliverErr.Error(), "incomplete") {
		t.Fatalf("expected hot-reloaded SMTP dial attempt instead of incomplete error, got %v", deliverErr)
	}
	select {
	case <-dialed:
	default:
		t.Fatal("expected Mailer to dial the dynamically pushed SMTP host/port")
	}
}
