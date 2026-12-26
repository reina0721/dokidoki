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

func TestLaTeXMathProtectionRichBlocksAndPhysicalTrialTruncation(t *testing.T) {
	proc := New()
	md := strings.Join([]string{
		"# Math & Systems Paper",
		"Inline formula $\\alpha_i * \\beta_j + x_1$ and literal prices $100 and $200 with ||secret spoiler|| and note[^fn1].",
		"$$\n\\sum_{i=1}^{n} f_i(x_i) * g_i(y_i) = \\int_0^\\infty e^{-t^2}\\,dt\n$$",
		"```go filename=\"solver.go\" {2,4-6}\nfunc Solve() int { return 42 }\n```",
		"```mermaid\nflowchart LR\n  A[\"Parse\"] --> B[\"Render\"]\n```",
		":::callout{type=\"important\" title=\"Invariant\"}\nZero data leakage across paywalls.\n:::",
		":::details{summary=\"Proof Sketch\" spoiler=\"true\"}\nExpandable proof content.\n:::",
		"| Engine | Latency |\n| :--- | ---: |\n| SQLite | 0.4ms |",
		"::embed[video:vid-42@125]",
		":::paywall",
		"## Secret Chapter",
		"Locked premium analysis paragraph one with ::embed[poll:poll-99] and ::attachment[att-1|dataset.zip].",
		"[^fn1]: Primary citation footnote.",
	}, "\n\n")

	out, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: md})
	if err != nil {
		t.Fatalf("Process rich markdown: %v", err)
	}
	if !out.HasMath || !out.HasCode {
		t.Fatalf("expected HasMath && HasCode, got math=%v code=%v", out.HasMath, out.HasCode)
	}
	// Verify TeX underscores and asterisks were NOT turned into <em> tags!
	if !strings.Contains(out.SanitizedHTML, `data-tex="\alpha_i * \beta_j + x_1"`) {
		t.Fatalf("inline TeX mangled by GFM: %s", out.SanitizedHTML)
	}
	if !strings.Contains(out.SanitizedHTML, `\sum_{i=1}^{n} f_i(x_i) * g_i(y_i)`) {
		t.Fatalf("display TeX mangled by GFM: %s", out.SanitizedHTML)
	}
	if !strings.Contains(out.SanitizedHTML, `data-filename="solver.go"`) || !strings.Contains(out.SanitizedHTML, `data-hl="2,4-6"`) {
		t.Fatalf("fenced code metadata missing: %s", out.SanitizedHTML)
	}
	if !strings.Contains(out.SanitizedHTML, `class="dk-mermaid"`) || !strings.Contains(out.SanitizedHTML, `data-callout="important"`) {
		t.Fatalf("mermaid or callout missing: %s", out.SanitizedHTML)
	}
	if len(out.EmbeddedRefs) != 2 || out.EmbeddedRefs[0].StartSeconds != 125 {
		t.Fatalf("expected video@125 + poll embeds, got %+v", out.EmbeddedRefs)
	}
	if out.PaywallAfterBlockID == "" {
		t.Fatalf("expected PaywallAfterBlockID to be captured")
	}

	// Second paywall divider must be rejected.
	if _, err := proc.Process(Input{Format: api.FormatMarkdown, Markdown: "Intro\n\n:::paywall\n\nMid\n\n:::paywall\n\nEnd"}); !errors.Is(err, ErrMultiplePaywalls) {
		t.Fatalf("expected ErrMultiplePaywalls, got %v", err)
	}

	// Physical trial-preview truncation must strip locked blocks, HTML, embeds, and markdown after :::paywall
	// while keeping full TOC structure.
	fullArt := api.Article{
		ArticleID:           "art-paywall-1",
		Title:               "Math & Systems Paper",
		Format:              out.Format,
		Markdown:            out.Markdown,
		ASTBlocks:           out.ASTBlocks,
		SanitizedHTML:       out.SanitizedHTML,
		TOC:                 out.TOC,
		Paragraphs:          out.Paragraphs,
		PaywallAfterBlockID: out.PaywallAfterBlockID,
		WordCount:           out.WordCount,
		ReadingTimeSeconds:  out.ReadingTimeSeconds,
		EmbeddedRefs:        out.EmbeddedRefs,
		AttachmentCount:     2,
		RequiredTierID:      "tier-pro",
	}
	trunc, gate := proc.TruncatePreview(fullArt, 3, api.VisibilityPaid)
	if !gate.Locked || gate.GateKind != api.VisibilityPaid || gate.HiddenBlockCount < 2 || gate.HiddenAttachmentCount != 2 {
		t.Fatalf("unexpected accessGate: %+v", gate)
	}
	if len(trunc.TOC) != 2 {
		t.Fatalf("expected full 2-heading TOC preserved in preview, got %+v", trunc.TOC)
	}
	if strings.Contains(trunc.Markdown, "Locked premium analysis") || strings.Contains(trunc.SanitizedHTML, "Locked premium analysis") {
		t.Fatalf("locked content leaked into preview! md=%q html=%q", trunc.Markdown, trunc.SanitizedHTML)
	}
	for _, ref := range trunc.EmbeddedRefs {
		if ref.Kind == "poll" {
			t.Fatalf("locked poll embed leaked into preview: %+v", trunc.EmbeddedRefs)
		}
	}

	// Errata by persistent blockId keeps blockId unchanged.
	targetBlk := out.ASTBlocks[1].ID
	edited, err := proc.ApplyErrataByAnchor(api.FormatAST, "", out.ASTBlocks, targetBlk, "", "literal prices", "exact prices")
	if err != nil {
		t.Fatalf("ApplyErrataByAnchor AST: %v", err)
	}
	if edited.ASTBlocks[1].ID != targetBlk || !strings.Contains(edited.ASTBlocks[1].Text, "exact prices") {
		t.Fatalf("expected blockId %q preserved after errata, got %+v", targetBlk, edited.ASTBlocks[1])
	}
}
