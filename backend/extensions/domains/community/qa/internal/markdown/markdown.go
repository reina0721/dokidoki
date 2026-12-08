// Package markdown renders GFM Markdown to XSS-sanitized HTML via goldmark
// and bluemonday, and extracts plain-text snippets for indexing and previews.
package markdown

import (
	"bytes"
	"errors"
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
)

const (
	MaxQuestionBodyBytes   = 128 * 1024
	MaxSupplementBodyBytes = 32 * 1024
	MaxAnswerBodyBytes     = 256 * 1024
)

var (
	ErrEmptyMarkdown    = errors.New("markdown content is empty")
	ErrMarkdownTooLarge = errors.New("markdown content exceeds size limit")

	codeLangClassRe = regexp.MustCompile(`^language-[a-zA-Z0-9_+-]{1,40}$`)
)

// Processor holds reusable, immutable goldmark and bluemonday instances safe for concurrent use.
type Processor struct {
	md     goldmark.Markdown
	ugc    *bluemonday.Policy
	strict *bluemonday.Policy
}

// New constructs a Markdown Processor configured with GFM and strict UGC HTML sanitization.
func New() *Processor {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(
			html.WithHardWraps(),
			html.WithXHTML(),
			// Raw HTML is parsed so safe inline elements pass to bluemonday,
			// which deterministically strips scripts, event handlers, and javascript: URLs.
			html.WithUnsafe(),
		),
	)
	ugc := bluemonday.UGCPolicy()
	ugc.AllowAttrs("class").Matching(codeLangClassRe).OnElements("code")
	return &Processor{
		md:     md,
		ugc:    ugc,
		strict: bluemonday.StrictPolicy(),
	}
}

// Render validates raw Markdown against maxBytes and returns normalized Markdown + sanitized HTML.
func (p *Processor) Render(raw string, maxBytes int) (normalized string, sanitizedHTML string, err error) {
	if p == nil {
		p = New()
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", ErrEmptyMarkdown
	}
	if maxBytes > 0 && len(raw) > maxBytes {
		return "", "", ErrMarkdownTooLarge
	}
	var buf bytes.Buffer
	if err := p.md.Convert([]byte(raw), &buf); err != nil {
		return "", "", err
	}
	return raw, p.ugc.Sanitize(buf.String()), nil
}

// PlainText strips HTML tags and collapses whitespace for search snippets and summaries.
func (p *Processor) PlainText(sanitizedHTML string, maxRunes int) string {
	if p == nil {
		p = New()
	}
	stripped := stdhtml.UnescapeString(p.strict.Sanitize(sanitizedHTML))
	collapsed := strings.Join(strings.Fields(strings.TrimSpace(stripped)), " ")
	if maxRunes <= 0 {
		return collapsed
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	return string(runes[:maxRunes])
}
