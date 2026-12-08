package mmdb

import (
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
)

type testRawSnap struct {
	mu       sync.RWMutex
	raw      []byte
	version  int64
	watchers []func([]byte, int64)
}

func (s *testRawSnap) Raw() ([]byte, int64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.raw, s.version
}

func (s *testRawSnap) WatchRaw(fn func([]byte, int64)) func() {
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

func (s *testRawSnap) push(v any) {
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

type testRuntimeCfg struct {
	snap *testRawSnap
}

func (t *testRuntimeCfg) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	raw, ver := t.snap.Raw()
	return raw, ver, len(raw) > 0, nil
}

func (t *testRuntimeCfg) SubscribeNamespace(_ string) runtimecfg.RawSnapshot {
	return t.snap
}

func TestLiveHotReloadMMDBPath(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "live-city.mmdb")
	if err := os.WriteFile(dbPath, buildTestCityMMDB(), 0o600); err != nil {
		t.Fatalf("write test mmdb: %v", err)
	}

	rcfg := &testRuntimeCfg{snap: &testRawSnap{}}
	r := New("").WithRuntimeCfg(rcfg)
	if err := r.Open(t.Context()); err != nil {
		t.Fatalf("Open empty: %v", err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	}()

	addr := netip.MustParseAddr("203.0.113.42")
	if _, found, err := r.LookupIP(t.Context(), addr, []string{"en"}); err != nil || found {
		t.Fatalf("expected unconfigured miss before push, got found=%v err=%v", found, err)
	}

	rcfg.snap.push(map[string]any{"mmdb_path": dbPath})
	loc, found, err := r.LookupIP(t.Context(), addr, []string{"en"})
	if err != nil || !found || loc.CountryCode != "CN" {
		t.Fatalf("expected CN after live hot-reload push, got (%+v, %v, %v)", loc, found, err)
	}

	rcfg.snap.push(map[string]any{"mmdb_path": ""})
	if _, found, err := r.LookupIP(t.Context(), addr, []string{"en"}); err != nil || found {
		t.Fatalf("expected empty miss after clearing mmdb_path, got found=%v err=%v", found, err)
	}
}
