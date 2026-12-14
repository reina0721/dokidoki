package webpolicy_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/platform/webpolicy"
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

type layerRecorder []transport.Layer

func (r *layerRecorder) AddLayer(v transport.Layer) error {
	*r = append(*r, v)
	return nil
}

func TestZeroConfigLoadAndManifestValidation(t *testing.T) {
	var m spi.Manifest
	if err := manifestfile.Read("extension.json", &m); err != nil {
		t.Fatalf("read extension.json: %v", err)
	}
	for _, u := range m.Units {
		if err := u.ValidateBindings(m.Format); err != nil {
			t.Fatalf("ValidateBindings(%s): %v", u.ID, err)
		}
	}

	if _, err := webpolicy.Load(t.Context(), configport.Values{}); err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if _, err := webpolicy.LoadAdmission(t.Context(), configport.Values{}); err != nil {
		t.Fatalf("LoadAdmission empty: %v", err)
	}
	lists, err := webpolicy.LoadListSettings(t.Context(), configport.Values{})
	if err != nil || lists.Active != 8 || lists.Waiting != 128 {
		t.Fatalf("LoadListSettings empty = (%+v, %v)", lists, err)
	}
}

func TestWebPolicyRuntimeCfgLiveHotReload(t *testing.T) {
	cfg, err := webpolicy.Load(t.Context(), configport.Values{"SERVER_ENV": "prod"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	var layers layerRecorder
	if err := webpolicy.BindAdmission(webpolicy.LayerInputs{
		Settings:   cfg,
		Layers:     &layers,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	}); err != nil {
		t.Fatalf("BindAdmission: %v", err)
	}
	if len(schemas.specs) != 2 || schemas.specs[0].Namespace != "platform.webpolicy" || schemas.specs[1].Namespace != "platform.upload.policy" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}
	expectedKeys := map[string]bool{
		"cors_allowed_origins":        false,
		"security_hsts_header":        false,
		"security_frame_options":      false,
		"security_referrer_policy":    false,
		"security_permissions_policy": false,
		"admission_default_mode":      false,
	}
	for _, f := range schemas.specs[0].Fields {
		if _, ok := expectedKeys[f.Key]; ok {
			expectedKeys[f.Key] = f.HotReload
		}
	}
	for k, ok := range expectedKeys {
		if !ok {
			t.Fatalf("schema field %q missing or not HotReload", k)
		}
	}

	mux := chi.NewRouter()
	for _, l := range layers {
		mux.Use(l.Wrap)
	}
	mux.Get("/ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	// Before hot-reload: untrusted origin denied, default DENY frame options.
	req := httptest.NewRequest(http.MethodGet, "https://api.example.test/ping", nil)
	req.Header.Set("Origin", "https://console.new.example")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("expected untrusted origin to be denied before override, got %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("expected default X-Frame-Options=DENY, got %q", w.Header().Get("X-Frame-Options"))
	}

	// Push live CORS + security policy updates from Console.
	rcfg.snapshot("platform.webpolicy").push(map[string]any{
		"cors_allowed_origins":        []string{"https://console.new.example"},
		"security_hsts_header":        "max-age=63072000; includeSubDomains",
		"security_frame_options":      "SAMEORIGIN",
		"security_referrer_policy":    "no-referrer",
		"security_permissions_policy": "camera=(), microphone=()",
		"admission_default_mode":      "enforce",
	})

	req = httptest.NewRequest(http.MethodGet, "https://api.example.test/ping", nil)
	req.Header.Set("Origin", "https://console.new.example")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Header().Get("Access-Control-Allow-Origin") != "https://console.new.example" {
		t.Fatalf("expected hot-reloaded CORS origin allowed, got %q", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Strict-Transport-Security") != "max-age=63072000; includeSubDomains" ||
		w.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		w.Header().Get("Referrer-Policy") != "no-referrer" ||
		w.Header().Get("Permissions-Policy") != "camera=(), microphone=()" {
		t.Fatalf("unexpected hot-reloaded security headers: %+v", w.Header())
	}

	// Verify admission_default_mode hot-reload on platform.webpolicy.admission.
	admCfg, err := webpolicy.LoadAdmission(t.Context(), configport.Values{
		"ADMISSION_LOGIN_POLICY": `{"maxInFlight":1}`,
	})
	if err != nil {
		t.Fatalf("LoadAdmission: %v", err)
	}
	admOut, err := webpolicy.BindAdmissionClock(webpolicy.AdmissionInputs{
		Settings:   admCfg,
		RuntimeCfg: rcfg,
	})
	if err != nil {
		t.Fatalf("BindAdmissionClock: %v", err)
	}

	// Hold the single in-flight slot.
	releaseFirst, firstAllowed := admOut.Policy.Begin(t.Context(), admission.Login, admission.Subject{})
	if !firstAllowed {
		t.Fatal("first admission slot must succeed")
	}
	defer releaseFirst()

	// Dynamic admission_default_mode is currently "enforce": second concurrent call must be rejected.
	releaseSecond, secondAllowed := admOut.Policy.Begin(t.Context(), admission.Login, admission.Subject{})
	if secondAllowed {
		releaseSecond()
		t.Fatal("expected second concurrent call to be rejected while admission_default_mode=enforce")
	}

	// Switch admission_default_mode live to "observe": concurrent call must now be allowed.
	rcfg.snapshot("platform.webpolicy").push(map[string]any{
		"admission_default_mode": "observe",
	})
	releaseThird, thirdAllowed := admOut.Policy.Begin(t.Context(), admission.Login, admission.Subject{})
	if !thirdAllowed {
		t.Fatal("expected call to be allowed after live switch to admission_default_mode=observe")
	}
	releaseThird()
}
