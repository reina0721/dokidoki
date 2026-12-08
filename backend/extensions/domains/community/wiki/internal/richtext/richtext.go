// Package richtext implements Markdown GFM rendering, bluemonday XSS sanitization,
// heading TOC extraction, inline asset-key discovery, and ASCII/CJK-safe slug and
// alias normalization for community wiki entries.
package richtext

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	stdhtml "html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/wiki/api"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

const (
	DefaultMaxBodyRunes = 100000
	MaxSlugRunes        = 120
	MaxAliasRunes       = 80
	MaxInlineImages     = 64
)

var (
	ErrEmptyBody      = errors.New("wiki body markdown is empty")
	ErrBodyTooLarge   = errors.New("wiki body markdown exceeds limit")
	ErrTooManyAliases = errors.New("too many wiki aliases")
	ErrInvalidAlias   = errors.New("invalid wiki alias")
)

var (
	headingIDRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
	codeLangClassRe = regexp.MustCompile(`^language-[a-zA-Z0-9_+-]{1,40}$`)
)

// Output holds the rendered, sanitized, and indexed representation of a wiki entry body.
type Output struct {
	BodyMarkdown string
	BodyHTML     string
	TOC          []api.TOCItem
	ImageKeys    []string
}

// Processor holds reusable, immutable goldmark and bluemonday instances safe for concurrent use.
type Processor struct {
	md     goldmark.Markdown
	ugc    *bluemonday.Policy
	strict *bluemonday.Policy
}

// New constructs a Processor with GFM Markdown parsing and strict UGC HTML sanitization.
func New() *Processor {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(
			html.WithHardWraps(),
			html.WithXHTML(),
			// Raw HTML is parsed so benign inline markup reaches bluemonday,
			// which deterministically strips scripts, event handlers, and unsafe URLs.
			html.WithUnsafe(),
		),
	)
	ugc := bluemonday.UGCPolicy()
	ugc.AllowAttrs("id").Matching(headingIDRe).OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	ugc.AllowAttrs("class").Matching(codeLangClassRe).OnElements("code")
	return &Processor{
		md:     md,
		ugc:    ugc,
		strict: bluemonday.StrictPolicy(),
	}
}

// Process validates, renders, sanitizes, and indexes wiki Markdown content.
func (p *Processor) Process(markdown string, maxRunes int) (Output, error) {
	if p == nil {
		p = New()
	}
	if maxRunes <= 0 {
		maxRunes = DefaultMaxBodyRunes
	}
	if strings.TrimSpace(markdown) == "" {
		return Output{}, ErrEmptyBody
	}
	if utf8.RuneCountInString(markdown) > maxRunes {
		return Output{}, ErrBodyTooLarge
	}

	source := []byte(markdown)
	doc := p.md.Parser().Parse(text.NewReader(source))

	toc := make([]api.TOCItem, 0)
	imageKeys := make([]string, 0)
	slugCounts := map[string]int{}

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) { // In-memory AST walk never produces an error.
		if !entering {
			return ast.WalkContinue, nil
		}
		if img, ok := n.(*ast.Image); ok {
			dest := strings.TrimSpace(string(img.Destination))
			if isManagedAssetKey(dest) && !slices.Contains(imageKeys, dest) && len(imageKeys) < MaxInlineImages {
				imageKeys = append(imageKeys, dest)
			}
		}
		return ast.WalkContinue, nil
	})

	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		heading, ok := child.(*ast.Heading)
		if !ok {
			continue
		}
		rawText := strings.TrimSpace(p.cleanText(extractNodeText(heading, source)))
		if rawText == "" {
			continue
		}
		id := uniqueHeadingID(rawText, slugCounts)
		heading.SetAttributeString("id", []byte(id))
		toc = append(toc, api.TOCItem{
			ID:    id,
			Level: heading.Level,
			Text:  rawText,
		})
	}

	var rendered bytes.Buffer
	if err := p.md.Renderer().Render(&rendered, source, doc); err != nil {
		return Output{}, err
	}
	sanitized := p.ugc.Sanitize(rendered.String())

	return Output{
		BodyMarkdown: markdown,
		BodyHTML:     sanitized,
		TOC:          toc,
		ImageKeys:    imageKeys,
	}, nil
}

// NormalizeSlug converts raw input into a normalized lowercase ASCII/CJK-safe slug.
// Returns ("", false) when the input produces an empty or oversized slug.
func NormalizeSlug(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	var b strings.Builder
	prevDash := false
	runeCount := 0
	for _, r := range strings.ToLower(trimmed) {
		if unicode.IsControl(r) {
			return "", false
		}
		if isSlugChar(r) {
			b.WriteRune(r)
			runeCount++
			prevDash = false
		} else if !prevDash && runeCount > 0 {
			b.WriteByte('-')
			runeCount++
			prevDash = true
		}
		if runeCount > MaxSlugRunes {
			return "", false
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" || utf8.RuneCountInString(slug) > MaxSlugRunes {
		return "", false
	}
	return slug, true
}

// NormalizeAliases trims, collapses whitespace, lowercases, and deduplicates aliases.
func NormalizeAliases(raw []string, maxCount int) ([]string, error) {
	if maxCount <= 0 {
		maxCount = 20
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		norm := normalizeAlias(item)
		if norm == "" {
			continue
		}
		if utf8.RuneCountInString(norm) > MaxAliasRunes {
			return nil, ErrInvalidAlias
		}
		if hasControlRune(norm) {
			return nil, ErrInvalidAlias
		}
		if !slices.Contains(out, norm) {
			out = append(out, norm)
			if len(out) > maxCount {
				return nil, ErrTooManyAliases
			}
		}
	}
	return out, nil
}

func normalizeAlias(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(strings.Join(fields, " "))
}

func hasControlRune(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func isSlugChar(r rune) bool {
	if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isManagedAssetKey(dest string) bool {
	if dest == "" || strings.HasPrefix(dest, "#") || strings.HasPrefix(dest, "/") {
		return false
	}
	lower := strings.ToLower(dest)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:") {
		return false
	}
	return !strings.Contains(dest, "://")
}

func (p *Processor) cleanText(raw string) string {
	stripped := p.strict.Sanitize(raw)
	return stdhtml.UnescapeString(stripped)
}

func extractNodeText(n ast.Node, source []byte) string {
	var buf strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) { // In-memory AST walk never errors.
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := cur.(type) {
		case *ast.Text:
			buf.Write(node.Segment.Value(source))
			if node.SoftLineBreak() || node.HardLineBreak() {
				buf.WriteByte(' ')
			}
		case *ast.String:
			buf.Write(node.Value)
		case *ast.RawHTML, *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return buf.String()
}

func uniqueHeadingID(headingText string, counts map[string]int) string {
	base := slugifyHeading(headingText)
	counts[base]++
	if counts[base] == 1 {
		return base
	}
	return base + "-" + strconv.Itoa(counts[base])
}

func slugifyHeading(headingText string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(headingText)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 64 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		sum := sha256.Sum256([]byte(strings.Join(strings.Fields(strings.TrimSpace(headingText)), " ")))
		slug = "section-" + hex.EncodeToString(sum[:])[:8]
	}
	return slug
}
