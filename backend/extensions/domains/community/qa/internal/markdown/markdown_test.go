package markdown

import (
	"strings"
	"testing"
)

func TestRenderSanitizesXSSAndPreservesGFM(t *testing.T) {
	proc := New()
	raw := "## Diagnosis\n\n```go\nfmt.Println(\"ok\")\n```\n\n<script>alert(1)</script><a href=\"javascript:evil()\" onclick=\"bad()\">click</a>"
	md, htmlOut, err := proc.Render(raw, MaxQuestionBodyBytes)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if md != raw {
		t.Fatalf("expected raw markdown preserved")
	}
	if strings.Contains(htmlOut, "<script") || strings.Contains(htmlOut, "javascript:") || strings.Contains(htmlOut, "onclick") {
		t.Fatalf("XSS payload survived sanitization: %s", htmlOut)
	}
	if !strings.Contains(htmlOut, "language-go") || !strings.Contains(htmlOut, "<h2>Diagnosis</h2>") {
		t.Fatalf("expected GFM heading and code block preserved, got: %s", htmlOut)
	}

	plain := proc.PlainText(htmlOut, 20)
	if plain == "" || strings.Contains(plain, "<") {
		t.Fatalf("unexpected plain text: %q", plain)
	}

	if _, _, err := proc.Render("   \n\t ", 100); err != ErrEmptyMarkdown {
		t.Fatalf("expected ErrEmptyMarkdown, got %v", err)
	}
	if _, _, err := proc.Render(strings.Repeat("a", 200), 100); err != ErrMarkdownTooLarge {
		t.Fatalf("expected ErrMarkdownTooLarge, got %v", err)
	}
}
