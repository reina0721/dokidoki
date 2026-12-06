package config_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/config"
)

type stubReader struct {
	raw []byte
}

func (s stubReader) GetRaw(_ context.Context, ns string) ([]byte, int64, bool, error) {
	if ns != config.Namespace || len(s.raw) == 0 {
		return nil, 0, false, nil
	}
	return s.raw, 3, true, nil
}

func TestConfigDefaultsOverridesAndSchema(t *testing.T) {
	def := config.Load(context.Background(), nil)
	if !def.DegradeToLocal || !def.AutoEmbedOnIndex || def.DefaultSemanticAlpha != 0.5 || def.DefaultImageMaxDistance != 12 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	loaded := config.Load(context.Background(), stubReader{
		raw: []byte(`{"degradeToLocal":false,"defaultSemanticAlpha":0.7,"defaultImageMaxDistance":8,"hotDecayHalfLifeHours":6,"hotWindowHours":48,"levenshteinMaxDistance":3}`),
	})
	if loaded.DegradeToLocal {
		t.Fatalf("expected degradeToLocal=false override")
	}
	if loaded.DefaultSemanticAlpha != 0.7 || loaded.DefaultImageMaxDistance != 8 || loaded.HotDecayHalfLifeHours != 6 || loaded.HotWindowHours != 48 || loaded.LevenshteinMaxDistance != 3 {
		t.Fatalf("unexpected override settings: %+v", loaded)
	}

	clamped := config.Load(context.Background(), stubReader{
		raw: []byte(`{"defaultSemanticAlpha":9.9,"defaultImageMaxDistance":-5,"hotDecayHalfLifeHours":0,"maxHistoryPerUser":99999}`),
	})
	if clamped.DefaultSemanticAlpha != def.DefaultSemanticAlpha ||
		clamped.DefaultImageMaxDistance != def.DefaultImageMaxDistance ||
		clamped.HotDecayHalfLifeHours != def.HotDecayHalfLifeHours ||
		clamped.MaxHistoryPerUser != def.MaxHistoryPerUser {
		t.Fatalf("out-of-range values not normalized: %+v", clamped)
	}

	spec := config.SchemaSpec()
	if spec.Namespace != "search" || spec.Owner != "domains.search" || len(spec.Fields) != 10 {
		t.Fatalf("unexpected schema spec: ns=%s owner=%s fields=%d", spec.Namespace, spec.Owner, len(spec.Fields))
	}
}
