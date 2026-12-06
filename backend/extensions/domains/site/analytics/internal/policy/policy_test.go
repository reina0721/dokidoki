package policy

import (
	"context"
	"testing"
)

type stubReader struct{ raw []byte }

func (r stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != Namespace || len(r.raw) == 0 {
		return nil, 0, false, nil
	}
	return r.raw, 4, true, nil
}

func TestLoadOverlaysCamelCaseConfigAndDefaults(t *testing.T) {
	raw := []byte(`{
		"enabled": false,
		"rollupIntervalMinutes": 15,
		"rawEventRetentionDays": 60,
		"maxQueryRangeDays": 90,
		"moderationSlaTargetSeconds": 900,
		"cacheTTLSeconds": 45
	}`)
	cfg := Load(t.Context(), stubReader{raw: raw})
	if cfg.Enabled ||
		cfg.RollupIntervalMinutes != 15 ||
		cfg.RawEventRetentionDays != 60 ||
		cfg.MaxQueryRangeDays != 90 ||
		cfg.ModerationSLATargetSeconds != 900 ||
		cfg.CacheTTLSeconds != 45 {
		t.Fatalf("unexpected overlaid config: %+v", cfg)
	}

	// Out-of-bounds fields revert to safe defaults.
	invalid := Load(t.Context(), stubReader{raw: []byte(`{"rollupIntervalMinutes": 1, "rawEventRetentionDays": 1, "maxQueryRangeDays": 9999, "moderationSlaTargetSeconds": 5, "cacheTTLSeconds": -1}`)})
	def := DefaultConfig()
	if invalid.RollupIntervalMinutes != def.RollupIntervalMinutes ||
		invalid.RawEventRetentionDays != def.RawEventRetentionDays ||
		invalid.MaxQueryRangeDays != def.MaxQueryRangeDays ||
		invalid.ModerationSLATargetSeconds != def.ModerationSLATargetSeconds ||
		invalid.CacheTTLSeconds != def.CacheTTLSeconds {
		t.Fatalf("expected fallback defaults %+v, got %+v", def, invalid)
	}

	spec := SchemaSpec()
	if spec.Namespace != Namespace || len(spec.Fields) != 6 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
