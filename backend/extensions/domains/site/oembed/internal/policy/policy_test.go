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
	return r.raw, 2, true, nil
}

func TestLoadOverlaysCamelCaseConfigAndOriginCheck(t *testing.T) {
	raw := []byte(`{
		"providerName": "DokiVideo",
		"providerUrl": "https://doki.tv/",
		"defaultWidth": 1280,
		"defaultHeight": 720,
		"allowedOrigins": ["https://doki.tv", "https://m.doki.tv/path"]
	}`)
	cfg := Load(t.Context(), stubReader{raw: raw})
	if cfg.ProviderName != "DokiVideo" || cfg.ProviderURL != "https://doki.tv" || cfg.DefaultWidth != 1280 || cfg.DefaultHeight != 720 {
		t.Fatalf("unexpected overlaid config: %+v", cfg)
	}
	if !cfg.OriginAllowed("https://m.doki.tv") || !cfg.OriginAllowed("https://doki.tv") {
		t.Fatal("expected configured origins to be allowed")
	}
	if cfg.OriginAllowed("https://evil.example") {
		t.Fatal("expected unlisted origin to be rejected")
	}
	spec := SchemaSpec()
	if spec.Namespace != Namespace || len(spec.Fields) != 5 {
		t.Fatalf("unexpected schema spec: %+v", spec)
	}
}
