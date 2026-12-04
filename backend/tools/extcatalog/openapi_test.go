package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenAPIAssemblesServerfullWithExactRouteParity(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out1 := filepath.Join(t.TempDir(), "openapi-1.yaml")
	out2 := filepath.Join(t.TempDir(), "openapi-2.yaml")
	if err := run(t.Context(), []string{"openapi", "-root", root, "-profile", "serverfull", "-out", out1}); err != nil {
		t.Fatalf("first openapi assembly failed: %v", err)
	}
	if err := run(t.Context(), []string{"openapi", "-root", root, "-profile", "serverfull", "-out", out2}); err != nil {
		t.Fatalf("second openapi assembly failed: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("extcatalog openapi output is not deterministic")
	}
	text := string(b1)
	for _, want := range []string{
		"openapi: 3.1.0",
		"paths:",
		"  /healthz:",
		"  /api/v1/auth/login:",
		"  /api/v1/admin/secrets/{resource}:",
		"  /api/v1/videos:",
		"  /api/v1/videos/{videoRef}/comments:",
		"  /api/v1/videos/{videoRef}/danmaku:",
		"  /api/v1/videos/{videoRef}/vote:",
		"  /api/v1/tags:",
		"  /api/v1/feed:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("assembled OpenAPI missing expected entry %q", want)
		}
	}
}

func TestParseOpenAPIPathsRejectsInvalidFragments(t *testing.T) {
	if _, err := parseOpenAPIPaths("info:\n  title: no paths\n"); err == nil {
		t.Fatal("expected error when paths section is absent")
	}
	if _, err := parseOpenAPIPaths("paths:\n  relative/path:\n    get:\n      summary: bad\n"); err == nil {
		t.Fatal("expected error for non-leading-slash path")
	}
}
