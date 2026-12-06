package richtext

import (
	"errors"
	"strings"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
)

func TestMarkdownXSSSanitizationStripsDangerousVectors(t *testing.T) {
	proc := New()
	md := strings.Join([]string{
		"# Security Audit",
		"Safe paragraph with **bold** and ~~strike~~.",
		`<script>alert("xss")</script>`,
		`<img src="https://cdn.example.com/a.png" onerror="alert(1)" alt="pic">`,
		`[click me](javascript:alert(1))`,
		`<a href="javascript:evil()" onclick="steal()">link</a>`,
	}, "\n\n")

	out, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: md})
	if err != nil {
		t.Fatalf("Process failed: %v", err)
	}
	lower := strings.ToLower(out.SanitizedHTML)
	for _, banned := range []string{"<script", "onerror=", "onclick=", "javascript:"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("sanitized HTML leaked XSS vector %q: %s", banned, out.SanitizedHTML)
		}
	}
	if !strings.Contains(out.SanitizedHTML, `<h1 id="security-audit">Security Audit</h1>`) {
		t.Fatalf("expected heading anchor id in sanitized HTML, got: %s", out.SanitizedHTML)
	}
	if !strings.Contains(out.SanitizedHTML, "<strong>bold</strong>") || !strings.Contains(out.SanitizedHTML, "<del>strike</del>") {
		t.Fatalf("expected GFM formatting preserved, got: %s", out.SanitizedHTML)
	}
}

func TestTOCAndDeterministicParagraphHashes(t *testing.T) {
	proc := New()
	md := "# Intro\n\nFirst   paragraph\twith   spaces.\n\n## Details\n\nSecond paragraph.\n\n## Details\n\nThird paragraph."
	out1, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: md})
	if err != nil {
		t.Fatalf("Process 1 failed: %v", err)
	}
	if len(out1.TOC) != 3 {
		t.Fatalf("expected 3 TOC entries, got %+v", out1.TOC)
	}
	if out1.TOC[0].ID != "intro" || out1.TOC[1].ID != "details" || out1.TOC[2].ID != "details-2" {
		t.Fatalf("unexpected TOC slugs: %+v", out1.TOC)
	}
	if len(out1.Paragraphs) != 3 {
		t.Fatalf("expected 3 paragraph anchors, got %+v", out1.Paragraphs)
	}
	wantFirst := ParagraphHash("First paragraph with spaces.")
	if len(out1.Paragraphs[0].Hash) != 16 || out1.Paragraphs[0].Hash != wantFirst {
		t.Fatalf("paragraph[0] hash=%q want=%q", out1.Paragraphs[0].Hash, wantFirst)
	}

	// Reordering or editing another paragraph preserves unchanged paragraph hash deterministically.
	mdEdited := "# Intro\n\nEdited first paragraph.\n\n## Details\n\nSecond paragraph."
	out2, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: mdEdited})
	if err != nil {
		t.Fatalf("Process 2 failed: %v", err)
	}
	if out2.Paragraphs[1].Hash != out1.Paragraphs[1].Hash {
		t.Fatalf("unchanged paragraph hash drifted: %q vs %q", out2.Paragraphs[1].Hash, out1.Paragraphs[1].Hash)
	}
}

func TestBilingualWordCountAndReadingTime(t *testing.T) {
	// 300 CJK runes (~60s) + 220 Latin words (~60s) => 520 words, 120s.
	cjk := strings.Repeat("\u6d4b\u8bd5\u6587\u7ae0\u5185\u5bb9", 50) // 6 * 50 = 300 CJK runes
	latin := strings.TrimSpace(strings.Repeat("word ", 220))
	words, secs := CountWordsAndReadingTime(cjk + " " + latin)
	if words != 520 {
		t.Fatalf("words=%d want=520", words)
	}
	if secs != 120 {
		t.Fatalf("readingTimeSeconds=%d want=120", secs)
	}

	// Short article respects 15s floor.
	shortWords, shortSecs := CountWordsAndReadingTime("Hello world")
	if shortWords != 2 || shortSecs != MinReadingTimeSecs {
		t.Fatalf("short words=%d secs=%d want 2/%d", shortWords, shortSecs, MinReadingTimeSecs)
	}
}

func TestStructuredASTPipelineAndEmbeds(t *testing.T) {
	proc := New()
	blocks := []api.ASTBlock{
		{Type: "heading", Level: 1, Text: "Deep Dive"},
		{Type: "paragraph", Text: "Intro text <script>alert(1)</script> end."},
		{Type: "code", Language: "go", Text: "fmt.Println(\"ok\")"},
		{Type: "quote", Text: "A notable quote"},
		{Type: "list", Items: []string{"Alpha", "Beta"}},
		{Type: "image", ImageKey: "article-image-key-1", Text: "Diagram"},
		{Type: "embed", EmbedKind: "video", EmbedID: "vid-100"},
		{Type: "divider"},
	}
	out, err := proc.Process(Input{Format: api.FormatAST, ASTBlocks: blocks})
	if err != nil {
		t.Fatalf("AST Process failed: %v", err)
	}
	if out.Format != api.FormatAST || len(out.ASTBlocks) != 8 {
		t.Fatalf("unexpected AST output: format=%s blocks=%d", out.Format, len(out.ASTBlocks))
	}
	if strings.Contains(strings.ToLower(out.SanitizedHTML), "<script") {
		t.Fatalf("AST HTML leaked script tag: %s", out.SanitizedHTML)
	}
	if len(out.TOC) != 1 || out.TOC[0].Text != "Deep Dive" {
		t.Fatalf("unexpected AST TOC: %+v", out.TOC)
	}
	if len(out.EmbeddedRefs) != 1 || out.EmbeddedRefs[0] != (api.EmbedRef{Kind: "video", ID: "vid-100"}) {
		t.Fatalf("unexpected AST embeds: %+v", out.EmbeddedRefs)
	}
	if len(out.ImageKeys) != 1 || out.ImageKeys[0] != "article-image-key-1" {
		t.Fatalf("unexpected AST imageKeys: %+v", out.ImageKeys)
	}
}

func TestMarkdownEmbedDirectiveAndLinkExtraction(t *testing.T) {
	proc := New()
	md := "# Title\n\nCheck ::embed[video:v-1] and [see moment](dokidoki://moment/m-2).\n\n::embed[collection:c-3]"
	out, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: md})
	if err != nil {
		t.Fatalf("Process failed: %v", err)
	}
	if len(out.EmbeddedRefs) != 3 {
		t.Fatalf("expected 3 embedded refs, got %+v", out.EmbeddedRefs)
	}
	if _, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: "::embed[unknown:x-1]"}); !errors.Is(err, ErrInvalidEmbed) {
		t.Fatalf("expected ErrInvalidEmbed for unknown kind, got %v", err)
	}
}

func TestApplyErrataMarkdownAndAST(t *testing.T) {
	proc := New()
	initial, err := proc.Process(Input{
		Format:   api.FormatMarkdown,
		Markdown: "# Guide\n\nFirst para has teh typo.\n\nSecond para also has teh word.",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Target the second paragraph specifically via its hash.
	secondHash := initial.Paragraphs[1].Hash
	updated, err := proc.ApplyErrata(api.FormatMarkdown, initial.Markdown, nil, secondHash, "teh", "the")
	if err != nil {
		t.Fatalf("ApplyErrata markdown failed: %v", err)
	}
	if !strings.Contains(updated.Markdown, "First para has teh typo.") || !strings.Contains(updated.Markdown, "Second para also has the word.") {
		t.Fatalf("errata did not target hashed paragraph accurately: %q", updated.Markdown)
	}

	// Missing excerpt returns ErrErrataExcerptNotFound.
	if _, err := proc.ApplyErrata(api.FormatMarkdown, initial.Markdown, nil, "", "nonexistent", "x"); !errors.Is(err, api.ErrErrataExcerptNotFound) {
		t.Fatalf("expected ErrErrataExcerptNotFound, got %v", err)
	}
}
