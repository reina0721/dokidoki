package store

import (
	"context"
	"testing"
)

type stubRuntimeCfg struct {
	raw []byte
}

func (s stubRuntimeCfg) GetRaw(_ context.Context, namespace string) ([]byte, int64, bool, error) {
	if namespace != libraryConfigNamespace || len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

func TestWatchLaterMaxQueueSizeRuntimeCfgOverride(t *testing.T) {
	rDefault := NewWatchLaterRepo(nil, nil, nil)
	if got := rDefault.maxQueueSize(context.Background()); got != defaultWatchLaterMaxItems {
		t.Fatalf("default maxQueueSize = %d, want %d", got, defaultWatchLaterMaxItems)
	}
	rCustom := NewWatchLaterRepo(nil, nil, stubRuntimeCfg{raw: []byte(`{"watchLaterMaxItems":50}`)})
	if got := rCustom.maxQueueSize(context.Background()); got != 50 {
		t.Fatalf("overridden maxQueueSize = %d, want 50", got)
	}
	rInvalid := NewWatchLaterRepo(nil, nil, stubRuntimeCfg{raw: []byte(`{"watchLaterMaxItems":0}`)})
	if got := rInvalid.maxQueueSize(context.Background()); got != defaultWatchLaterMaxItems {
		t.Fatalf("zero override should fallback to %d, got %d", defaultWatchLaterMaxItems, got)
	}
}
