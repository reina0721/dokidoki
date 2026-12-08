package mediaproc_test

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc"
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

func writeSamplePNG(t *testing.T, dir string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 120, G: 180, B: 220, A: 255})
		}
	}
	p := filepath.Join(dir, "sample.png")
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create sample png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close() // Closing temporary PNG after failed encode before test abort.
		t.Fatalf("encode png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close sample png: %v", err)
	}
	return p
}

func TestZeroConfigSchemaAndLiveHotReload(t *testing.T) {
	cfg, err := mediaproc.Load(t.Context(), configport.Values{})
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	rcfg := newFakeRuntimeCfg()
	schemas := &schemaRecorder{}
	proc, err := mediaproc.Bind(mediaproc.Inputs{
		Settings:   cfg,
		RuntimeCfg: rcfg,
		Schemas:    schemas,
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(schemas.specs) != 1 || schemas.specs[0].Namespace != "integrations.mediaproc" {
		t.Fatalf("unexpected schemas: %+v", schemas.specs)
	}

	dir := t.TempDir()
	imgPath := writeSamplePNG(t, dir, 10, 10) // 100 pixels
	req := mediaprocport.ImageRequest{
		InputPath: imgPath,
		OutputDir: filepath.Join(dir, "out1"),
		Sizes:     []mediaprocport.ImageSizeSpec{{Preset: "thumb", MaxWidth: 8, MaxHeight: 8, Format: "jpeg", Quality: 80}},
	}
	if _, err := proc.ProcessImage(t.Context(), req); err != nil {
		t.Fatalf("default ProcessImage failed: %v", err)
	}

	// Lower max_pixels dynamically below 100 pixels; image must now be rejected live.
	rcfg.snapshot("integrations.mediaproc").push(map[string]any{"max_pixels": 50})
	req.OutputDir = filepath.Join(dir, "out2")
	if _, err := proc.ProcessImage(t.Context(), req); err == nil {
		t.Fatal("expected ProcessImage rejection after lowering max_pixels via runtimecfg")
	}

	// Raise max_pixels dynamically above 100 pixels; image succeeds again without restart.
	rcfg.snapshot("integrations.mediaproc").push(map[string]any{"max_pixels": 1000})
	req.OutputDir = filepath.Join(dir, "out3")
	if _, err := proc.ProcessImage(t.Context(), req); err != nil {
		t.Fatalf("expected ProcessImage success after raising max_pixels, got %v", err)
	}
}
