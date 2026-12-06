package config

import (
	"context"
	"testing"
)

type stubReader struct {
	raw []byte
}

func (s stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != Namespace || len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 1, true, nil
}

func TestConfigLoadAndClamping(t *testing.T) {
	def := Load(t.Context(), nil)
	if def.HotGravity != 1.8 || def.MaxTopicsPerWork != 10 || def.MaxHostsPerTopic != 10 || def.TrendingCacheTTLSeconds != 60 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	loaded := Load(t.Context(), stubReader{raw: []byte(`{
		"hotGravity": 2.4,
		"maxTopicsPerWork": 8,
		"maxHostsPerTopic": 99,
		"maxPinnedWorksPerTopic": 15,
		"maxTimelineEventsPerTopic": 500,
		"trendingCacheTtlSeconds": 120
	}`)})
	if loaded.HotGravity != 2.4 {
		t.Fatalf("hotGravity = %v, want 2.4", loaded.HotGravity)
	}
	if loaded.MaxTopicsPerWork != 8 {
		t.Fatalf("maxTopicsPerWork = %d, want 8", loaded.MaxTopicsPerWork)
	}
	if loaded.MaxHostsPerTopic != MaxHostsPerTopic {
		t.Fatalf("maxHostsPerTopic = %d, want clamped %d", loaded.MaxHostsPerTopic, MaxHostsPerTopic)
	}
	if loaded.MaxPinnedWorksPerTopic != 15 || loaded.MaxTimelineEventsPerTopic != 500 || loaded.TrendingCacheTTLSeconds != 120 {
		t.Fatalf("unexpected loaded settings: %+v", loaded)
	}

	spec := SchemaSpec()
	if spec.Namespace != "topics" || spec.Owner != "domains.topics" || len(spec.Fields) != 6 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
