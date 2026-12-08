package richtext

import (
	"errors"
	"strings"
	"testing"
)

func TestProcessSanitizesXSSExtractsTOCAndImages(t *testing.T) {
	p := New()
	md := "# Overview\n\n## Details\n\n## Details\n\n<script>alert(1)</script><img src=\"x\" onerror=\"alert(2)\">\n\n![local](uploads/wiki-image/a1.webp)\n![ext](https://example.com/pic.png)\n\n```go\nfmt.Println(\"hi\")\n```"

	out, err := p.Process(md, 10000)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if strings.Contains(out.BodyHTML, "<script>") || strings.Contains(out.BodyHTML, "onerror") {
		t.Fatalf("XSS payload survived sanitization: %s", out.BodyHTML)
	}
	if len(out.TOC) != 3 {
		t.Fatalf("TOC len = %d, want 3: %+v", len(out.TOC), out.TOC)
	}
	if out.TOC[0].ID != "overview" || out.TOC[1].ID != "details" || out.TOC[2].ID != "details-2" {
		t.Fatalf("unexpected TOC IDs: %+v", out.TOC)
	}
	if len(out.ImageKeys) != 1 || out.ImageKeys[0] != "uploads/wiki-image/a1.webp" {
		t.Fatalf("unexpected managed image keys: %+v", out.ImageKeys)
	}

	if _, err := p.Process("   ", 1000); !errors.Is(err, ErrEmptyBody) {
		t.Fatalf("empty body err = %v, want ErrEmptyBody", err)
	}
	if _, err := p.Process("abcdef", 3); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("oversized body err = %v, want ErrBodyTooLarge", err)
	}
}

func TestNormalizeSlugAndAliases(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"AMV Editing Guide!", "amv-editing-guide", true},
		{"  MAD 剪辑 / 术语  ", "mad-剪辑-术语", true},
		{"アニメ_用語", "アニメ-用語", true},
		{"---!!!---", "", false},
		{"bad\x00slug", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeSlug(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeSlug(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	aliases, err := NormalizeAliases([]string{"  AMV ", "amv", "MAD   剪辑", "", "mad 剪辑"}, 5)
	if err != nil {
		t.Fatalf("NormalizeAliases: %v", err)
	}
	if len(aliases) != 2 || aliases[0] != "amv" || aliases[1] != "mad 剪辑" {
		t.Fatalf("unexpected aliases: %+v", aliases)
	}
	if _, err := NormalizeAliases([]string{"a", "b", "c"}, 2); !errors.Is(err, ErrTooManyAliases) {
		t.Fatalf("expected ErrTooManyAliases, got %v", err)
	}
	if _, err := NormalizeAliases([]string{"bad\nalias"}, 5); err != nil {
		// Note: strings.Fields collapses \n into space; test non-whitespace control rune instead.
		t.Fatalf("unexpected error for newline whitespace: %v", err)
	}
	if _, err := NormalizeAliases([]string{"bad\x07bell"}, 5); !errors.Is(err, ErrInvalidAlias) {
		t.Fatalf("expected ErrInvalidAlias for control char, got %v", err)
	}
}
