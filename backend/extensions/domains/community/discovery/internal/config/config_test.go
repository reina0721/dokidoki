package config_test

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/discovery/internal/config"
)

type stubReader struct {
	raw []byte
	ok  bool
}

func (s stubReader) GetRaw(_ context.Context, _ string) ([]byte, int64, bool, error) {
	return s.raw, 1, s.ok, nil
}

func TestSchemaSpecContainsAllRequiredKeys(t *testing.T) {
	spec := config.SchemaSpec()
	if spec.Namespace != "discovery" || spec.Owner != "domains.discovery" {
		t.Fatalf("unexpected spec header: %+v", spec)
	}
	want := []string{
		"cfWeight", "tagWeight", "hotWeight", "hotGravity",
		"viewWeight", "likeWeight", "coinWeight", "favoriteWeight",
		"commentWeight", "repostWeight", "authorScatterWindow",
		"exposureDedupeHours", "coldStartMaxFollowers",
		"coldStartSharePercent", "defaultGeoPrecision",
	}
	if len(spec.Fields) != len(want) {
		t.Fatalf("fields len=%d, want %d", len(spec.Fields), len(want))
	}
	seen := map[string]bool{}
	for _, f := range spec.Fields {
		seen[f.Key] = true
		if !f.HotReload {
			t.Errorf("field %s expected HotReload=true", f.Key)
		}
		if f.DescriptionKey == "" {
			t.Errorf("field %s missing DescriptionKey", f.Key)
		}
	}
	for _, k := range want {
		if !seen[k] {
			t.Errorf("missing required config key %q", k)
		}
	}
}

func TestLoadOverridesAndNormalization(t *testing.T) {
	def := config.Load(context.Background(), nil)
	if def.HotGravity != 1.5 || def.AuthorScatterWindow != 3 || def.ColdStartMaxFollowers != 1000 || def.DefaultGeoPrecision != 5 {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	raw := []byte(`{
		"cfWeight": 0.5,
		"tagWeight": 0.25,
		"hotWeight": 0.25,
		"hotGravity": 2.0,
		"viewWeight": 2.0,
		"likeWeight": 10.0,
		"coinWeight": 20.0,
		"favoriteWeight": 15.0,
		"commentWeight": 8.0,
		"repostWeight": 16.0,
		"authorScatterWindow": 4,
		"exposureDedupeHours": 48,
		"coldStartMaxFollowers": 500,
		"coldStartSharePercent": 25,
		"defaultGeoPrecision": 6
	}`)
	got := config.Load(context.Background(), stubReader{raw: raw, ok: true})
	if got.CFWeight != 0.5 || got.HotGravity != 2.0 || got.AuthorScatterWindow != 4 ||
		got.ExposureDedupeHours != 48 || got.ColdStartMaxFollowers != 500 ||
		got.ColdStartSharePercent != 25 || got.DefaultGeoPrecision != 6 {
		t.Fatalf("override load mismatch: %+v", got)
	}

	// Out-of-bounds values normalize safely back to bounds/defaults.
	bad := []byte(`{"hotGravity": 99, "authorScatterWindow": 0, "defaultGeoPrecision": 12, "coldStartSharePercent": 150}`)
	norm := config.Load(context.Background(), stubReader{raw: bad, ok: true})
	if norm.HotGravity != 1.5 || norm.AuthorScatterWindow != 3 || norm.DefaultGeoPrecision != 5 || norm.ColdStartSharePercent != 100 {
		t.Fatalf("normalization failed: %+v", norm)
	}
}
