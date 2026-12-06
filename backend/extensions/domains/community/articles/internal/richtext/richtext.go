// Package richtext implements the dual Markdown / structured AST processing pipeline:
// goldmark GFM parsing and rendering, bluemonday XSS sanitization, TOC extraction,
// deterministic paragraph anchor hashing, bilingual word count & reading time estimation,
// internal embed reference extraction, and errata excerpt replacement.
package richtext

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	stdhtml "html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/api"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

const (
	MaxMarkdownBytes   = 512 * 1024
	MaxASTBlocks       = 2000
	MaxEmbedRefs       = 32
	MinReadingTimeSecs = 15
	cjkWordsPerMinute  = 300.0
	latWordsPerMinute  = 220.0
	previewMaxRunes    = 80
)

var (
	ErrInvalidFormat   = errors.New("invalid article format")
	ErrEmptyContent    = errors.New("article content is empty")
	ErrContentTooLarge = errors.New("article content exceeds size limit")
	ErrInvalidAST      = errors.New("invalid article AST block")
	ErrInvalidEmbed    = errors.New("invalid internal embed reference")
	ErrTooManyEmbeds   = errors.New("too many embedded references")
)

var (
	headingIDRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
	codeLangClassRe = regexp.MustCompile(`^language-[a-zA-Z0-9_+-]{1,40}$`)
	codeLangRe      = regexp.MustCompile(`^[a-zA-Z0-9_+-]{0,40}$`)
	embedDirective  = regexp.MustCompile(`::embed\[([a-zA-Z0-9_-]+):([a-zA-Z0-9._:-]+)\]`)
	dokidokiLinkRe  = regexp.MustCompile(`^dokidoki://(?:embed/)?([a-zA-Z0-9_-]+)/([a-zA-Z0-9._:-]+)$`)
)

// Input carries either raw Markdown or structured AST blocks plus optional explicit embed refs.
type Input struct {
	Format       string
	Markdown     string
	ASTBlocks    []api.ASTBlock
	EmbeddedRefs []api.EmbedRef
}

// Output contains the canonicalized, sanitized, and indexed representation of an article body.
type Output struct {
	Format             string
	Markdown           string
	ASTBlocks          []api.ASTBlock
	SanitizedHTML      string
	WordCount          int
	ReadingTimeSeconds int
	TOC                []api.TOCEntry
	Paragraphs         []api.ParagraphAnchor
	EmbeddedRefs       []api.EmbedRef
	ImageKeys          []string
}

// Processor holds reusable, immutable goldmark and bluemonday configurations safe for concurrent use.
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
			// Raw HTML is parsed so safe inline markup passes through to bluemonday,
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

// NormalizeParagraph collapses whitespace so equivalent paragraph text hashes identically.
func NormalizeParagraph(raw string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
}

// ParagraphHash computes the deterministic SHA-256 hex[:16] anchor hash of normalized block text.
func ParagraphHash(normalized string) string {
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])[:16]
}

// ValidEmbedKind reports whether kind is a supported internal embeddable entity type.
func ValidEmbedKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "video", "moment", "article", "collection":
		return true
	default:
		return false
	}
}

// Process validates, renders, sanitizes, and indexes either Markdown or structured AST input.
func (p *Processor) Process(in Input) (Output, error) {
	if p == nil {
		p = New()
	}
	format := strings.ToLower(strings.TrimSpace(in.Format))
	if format == "" {
		if len(in.ASTBlocks) > 0 && strings.TrimSpace(in.Markdown) == "" {
			format = api.FormatAST
		} else {
			format = api.FormatMarkdown
		}
	}

	var (
		canonicalMD string
		blocks      []api.ASTBlock
		embedRefs   []api.EmbedRef
		imageKeys   []string
	)

	switch format {
	case api.FormatMarkdown:
		if len(in.Markdown) > MaxMarkdownBytes {
			return Output{}, ErrContentTooLarge
		}
		if strings.TrimSpace(in.Markdown) == "" {
			return Output{}, ErrEmptyContent
		}
		canonicalMD = in.Markdown
	case api.FormatAST:
		if len(in.ASTBlocks) == 0 {
			return Output{}, ErrEmptyContent
		}
		if len(in.ASTBlocks) > MaxASTBlocks {
			return Output{}, ErrContentTooLarge
		}
		validated, md, refs, imgs, err := validateAndRenderAST(in.ASTBlocks)
		if err != nil {
			return Output{}, err
		}
		if len(md) > MaxMarkdownBytes {
			return Output{}, ErrContentTooLarge
		}
		blocks = validated
		canonicalMD = md
		embedRefs = append(embedRefs, refs...)
		imageKeys = append(imageKeys, imgs...)
	default:
		return Output{}, ErrInvalidFormat
	}

	for _, r := range in.EmbeddedRefs {
		ref, err := normalizeEmbedRef(r.Kind, r.ID)
		if err != nil {
			return Output{}, err
		}
		embedRefs = appendUniqueEmbed(embedRefs, ref)
	}

	source := []byte(canonicalMD)
	doc := p.md.Parser().Parse(text.NewReader(source))

	toc := make([]api.TOCEntry, 0)
	paragraphs := make([]api.ParagraphAnchor, 0)
	slugCounts := map[string]int{}
	var plainParts []string

	// Walk all inline nodes to extract dokidoki:// embed links and inline images.
	var walkErr error
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) { // Walk error is captured in walkErr below.
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Link:
			dest := strings.TrimSpace(string(node.Destination))
			if m := dokidokiLinkRe.FindStringSubmatch(dest); len(m) == 3 {
				ref, err := normalizeEmbedRef(m[1], m[2])
				if err != nil {
					walkErr = err
					return ast.WalkStop, err
				}
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
		case *ast.Image:
			dest := strings.TrimSpace(string(node.Destination))
			if dest != "" && !slices.Contains(imageKeys, dest) {
				imageKeys = append(imageKeys, dest)
			}
		}
		return ast.WalkContinue, nil
	})
	if walkErr != nil {
		return Output{}, walkErr
	}

	// Inspect top-level document children to build TOC, deterministic paragraph hashes, and plain text.
	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		switch node := child.(type) {
		case *ast.Heading:
			rawText := p.cleanText(extractNodeText(node, source))
			if rawText == "" {
				continue
			}
			slug := uniqueHeadingID(rawText, slugCounts)
			node.SetAttributeString("id", []byte(slug))
			toc = append(toc, api.TOCEntry{
				ID:    slug,
				Level: node.Level,
				Text:  rawText,
			})
			plainParts = append(plainParts, rawText)

		case *ast.Paragraph:
			raw := extractNodeText(node, source)
			extracted, err := extractDirectiveEmbeds(raw)
			if err != nil {
				return Output{}, err
			}
			for _, ref := range extracted {
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
			stripped := embedDirective.ReplaceAllString(raw, " ")
			norm := NormalizeParagraph(p.cleanText(stripped))
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.Blockquote, *ast.List:
			raw := extractNodeText(node, source)
			extracted, err := extractDirectiveEmbeds(raw)
			if err != nil {
				return Output{}, err
			}
			for _, ref := range extracted {
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
			stripped := embedDirective.ReplaceAllString(raw, " ")
			norm := NormalizeParagraph(p.cleanText(stripped))
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.FencedCodeBlock, *ast.CodeBlock:
			raw := extractCodeLines(node, source)
			norm := NormalizeParagraph(raw)
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		default:
			// GFM tables or extension blocks still contribute plain text and paragraph anchors.
			raw := extractNodeText(node, source)
			norm := NormalizeParagraph(p.cleanText(raw))
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)
		}
	}

	if len(embedRefs) > MaxEmbedRefs {
		return Output{}, ErrTooManyEmbeds
	}

	var rendered bytes.Buffer
	if err := p.md.Renderer().Render(&rendered, source, doc); err != nil {
		return Output{}, err
	}
	sanitized := p.ugc.Sanitize(rendered.String())

	fullPlain := strings.Join(plainParts, "\n")
	wordCount, readingSeconds := CountWordsAndReadingTime(fullPlain)

	if embedRefs == nil {
		embedRefs = []api.EmbedRef{}
	}
	if imageKeys == nil {
		imageKeys = []string{}
	}

	return Output{
		Format:             format,
		Markdown:           canonicalMD,
		ASTBlocks:          blocks,
		SanitizedHTML:      sanitized,
		WordCount:          wordCount,
		ReadingTimeSeconds: readingSeconds,
		TOC:                toc,
		Paragraphs:         paragraphs,
		EmbeddedRefs:       embedRefs,
		ImageKeys:          imageKeys,
	}, nil
}

// CountWordsAndReadingTime counts each CJK rune as 1 word and each contiguous Latin/digit run
// as 1 word, returning total words and estimated reading time in seconds (minimum 15s).
func CountWordsAndReadingTime(plain string) (int, int) {
	var cjkCount, latinWords int
	inLatin := false
	runes := []rune(plain)
	for i, r := range runes {
		if isCJKRune(r) {
			cjkCount++
			if inLatin {
				latinWords++
				inLatin = false
			}
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			inLatin = true
			continue
		}
		// Keep internal apostrophes and hyphens inside a single Latin word (e.g. "don't", "go-diff").
		if inLatin && (r == '\'' || r == '-') && i+1 < len(runes) && (unicode.IsLetter(runes[i+1]) || unicode.IsDigit(runes[i+1])) && !isCJKRune(runes[i+1]) {
			continue
		}
		if inLatin {
			latinWords++
			inLatin = false
		}
	}
	if inLatin {
		latinWords++
	}
	total := cjkCount + latinWords
	seconds := int(math.Ceil(float64(cjkCount)/cjkWordsPerMinute*60.0 + float64(latinWords)/latWordsPerMinute*60.0))
	if seconds < MinReadingTimeSecs {
		seconds = MinReadingTimeSecs
	}
	return total, seconds
}

// ApplyErrata applies a suggested excerpt replacement onto either Markdown or AST article content
// and re-runs the full richtext processing pipeline.
func (p *Processor) ApplyErrata(format, markdown string, astBlocks []api.ASTBlock, paragraphHash, originalExcerpt, suggestedExcerpt string) (Output, error) {
	if p == nil {
		p = New()
	}
	if originalExcerpt == "" {
		return Output{}, api.ErrErrataExcerptNotFound
	}
	targetHash := strings.TrimSpace(paragraphHash)

	switch strings.ToLower(strings.TrimSpace(format)) {
	case api.FormatAST:
		updated := cloneASTBlocks(astBlocks)
		replaced := false
		if targetHash != "" {
			for i := range updated {
				if p.astBlockMatchesHash(updated[i], targetHash) && replaceInASTBlock(&updated[i], originalExcerpt, suggestedExcerpt) {
					replaced = true
					break
				}
			}
		}
		if !replaced {
			for i := range updated {
				if replaceInASTBlock(&updated[i], originalExcerpt, suggestedExcerpt) {
					replaced = true
					break
				}
			}
		}
		if !replaced {
			return Output{}, api.ErrErrataExcerptNotFound
		}
		return p.Process(Input{
			Format:    api.FormatAST,
			ASTBlocks: updated,
		})

	default:
		nextMD, ok := p.replaceInMarkdown(markdown, targetHash, originalExcerpt, suggestedExcerpt)
		if !ok {
			return Output{}, api.ErrErrataExcerptNotFound
		}
		return p.Process(Input{
			Format:   api.FormatMarkdown,
			Markdown: nextMD,
		})
	}
}

func (p *Processor) replaceInMarkdown(markdown, targetHash, originalExcerpt, suggestedExcerpt string) (string, bool) {
	if targetHash != "" {
		source := []byte(markdown)
		doc := p.md.Parser().Parse(text.NewReader(source))
		for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
			start, stop, hasSpan := nodeByteSpan(child)
			if !hasSpan || start < 0 || stop > len(source) || start >= stop {
				continue
			}
			var raw string
			switch child.(type) {
			case *ast.FencedCodeBlock, *ast.CodeBlock:
				raw = extractCodeLines(child, source)
			default:
				raw = p.cleanText(embedDirective.ReplaceAllString(extractNodeText(child, source), " "))
			}
			norm := NormalizeParagraph(raw)
			if norm == "" || ParagraphHash(norm) != targetHash {
				continue
			}
			segment := markdown[start:stop]
			if strings.Contains(segment, originalExcerpt) {
				replacedSeg := strings.Replace(segment, originalExcerpt, suggestedExcerpt, 1)
				return markdown[:start] + replacedSeg + markdown[stop:], true
			}
		}
	}
	if !strings.Contains(markdown, originalExcerpt) {
		return "", false
	}
	return strings.Replace(markdown, originalExcerpt, suggestedExcerpt, 1), true
}

func (p *Processor) astBlockMatchesHash(b api.ASTBlock, targetHash string) bool {
	var raw string
	switch b.Type {
	case "paragraph", "quote":
		raw = p.cleanText(b.Text)
	case "code":
		raw = b.Text
	case "list":
		raw = p.cleanText(strings.Join(b.Items, " "))
	default:
		return false
	}
	norm := NormalizeParagraph(raw)
	return norm != "" && ParagraphHash(norm) == targetHash
}

func replaceInASTBlock(b *api.ASTBlock, originalExcerpt, suggestedExcerpt string) bool {
	if strings.Contains(b.Text, originalExcerpt) {
		b.Text = strings.Replace(b.Text, originalExcerpt, suggestedExcerpt, 1)
		return true
	}
	for i := range b.Items {
		if strings.Contains(b.Items[i], originalExcerpt) {
			b.Items[i] = strings.Replace(b.Items[i], originalExcerpt, suggestedExcerpt, 1)
			return true
		}
	}
	return false
}

func cloneASTBlocks(in []api.ASTBlock) []api.ASTBlock {
	out := make([]api.ASTBlock, len(in))
	for i, b := range in {
		if len(b.Items) > 0 {
			b.Items = slices.Clone(b.Items)
		}
		out[i] = b
	}
	return out
}

func validateAndRenderAST(in []api.ASTBlock) ([]api.ASTBlock, string, []api.EmbedRef, []string, error) {
	validated := make([]api.ASTBlock, 0, len(in))
	var mdParts []string
	var embeds []api.EmbedRef
	var images []string

	for i, raw := range in {
		b := raw
		b.ID = strings.TrimSpace(b.ID)
		if b.ID == "" {
			b.ID = "blk-" + strconv.Itoa(i+1)
		}
		b.Type = strings.ToLower(strings.TrimSpace(b.Type))

		switch b.Type {
		case "heading":
			b.Text = strings.TrimSpace(b.Text)
			if b.Level < 1 || b.Level > 6 || b.Text == "" {
				return nil, "", nil, nil, ErrInvalidAST
			}
			mdParts = append(mdParts, strings.Repeat("#", b.Level)+" "+b.Text)

		case "paragraph":
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" {
				return nil, "", nil, nil, ErrInvalidAST
			}
			mdParts = append(mdParts, b.Text)

		case "code":
			b.Language = strings.TrimSpace(b.Language)
			if !codeLangRe.MatchString(b.Language) {
				return nil, "", nil, nil, ErrInvalidAST
			}
			mdParts = append(mdParts, "```"+b.Language+"\n"+b.Text+"\n```")

		case "quote":
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" {
				return nil, "", nil, nil, ErrInvalidAST
			}
			lines := strings.Split(b.Text, "\n")
			for j := range lines {
				lines[j] = "> " + lines[j]
			}
			mdParts = append(mdParts, strings.Join(lines, "\n"))

		case "list":
			if len(b.Items) == 0 {
				return nil, "", nil, nil, ErrInvalidAST
			}
			cleanItems := make([]string, 0, len(b.Items))
			var listLines []string
			for _, item := range b.Items {
				trimmed := strings.TrimSpace(item)
				if trimmed == "" {
					continue
				}
				cleanItems = append(cleanItems, trimmed)
				listLines = append(listLines, "- "+trimmed)
			}
			if len(cleanItems) == 0 {
				return nil, "", nil, nil, ErrInvalidAST
			}
			b.Items = cleanItems
			mdParts = append(mdParts, strings.Join(listLines, "\n"))

		case "image":
			b.ImageKey = strings.TrimSpace(b.ImageKey)
			b.Text = strings.TrimSpace(b.Text)
			if b.ImageKey == "" {
				return nil, "", nil, nil, ErrInvalidAST
			}
			if !slices.Contains(images, b.ImageKey) {
				images = append(images, b.ImageKey)
			}
			alt := strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(b.Text)
			mdParts = append(mdParts, "!["+alt+"]("+b.ImageKey+")")

		case "embed":
			ref, err := normalizeEmbedRef(b.EmbedKind, b.EmbedID)
			if err != nil {
				return nil, "", nil, nil, err
			}
			b.EmbedKind = ref.Kind
			b.EmbedID = ref.ID
			embeds = appendUniqueEmbed(embeds, ref)
			mdParts = append(mdParts, "::embed["+ref.Kind+":"+ref.ID+"]")

		case "divider":
			mdParts = append(mdParts, "---")

		default:
			return nil, "", nil, nil, ErrInvalidAST
		}
		validated = append(validated, b)
	}

	return validated, strings.Join(mdParts, "\n\n"), embeds, images, nil
}

func normalizeEmbedRef(kind, id string) (api.EmbedRef, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	v := strings.TrimSpace(id)
	if !ValidEmbedKind(k) || v == "" || len(v) > 128 {
		return api.EmbedRef{}, ErrInvalidEmbed
	}
	return api.EmbedRef{Kind: k, ID: v}, nil
}

func appendUniqueEmbed(refs []api.EmbedRef, ref api.EmbedRef) []api.EmbedRef {
	for _, existing := range refs {
		if existing.Kind == ref.Kind && existing.ID == ref.ID {
			return refs
		}
	}
	return append(refs, ref)
}

func extractDirectiveEmbeds(raw string) ([]api.EmbedRef, error) {
	matches := embedDirective.FindAllStringSubmatch(raw, -1)
	if len(matches) == 0 {
		return nil, nil
	}
	out := make([]api.EmbedRef, 0, len(matches))
	for _, m := range matches {
		ref, err := normalizeEmbedRef(m[1], m[2])
		if err != nil {
			return nil, err
		}
		out = appendUniqueEmbed(out, ref)
	}
	return out, nil
}

func (p *Processor) cleanText(raw string) string {
	stripped := p.strict.Sanitize(raw)
	return stdhtml.UnescapeString(stripped)
}

func extractNodeText(n ast.Node, source []byte) string {
	var buf strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) { // In-memory AST walk never produces an error.
		if !entering {
			if cur.Kind() == ast.KindParagraph || cur.Kind() == ast.KindListItem {
				buf.WriteByte(' ')
			}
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
		case *ast.CodeSpan:
			// Walk will visit children (*ast.Text) of CodeSpan.
		case *ast.RawHTML:
			// Skip raw HTML tags from plain text / paragraph hashes.
			return ast.WalkSkipChildren, nil
		case *ast.HTMLBlock:
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return buf.String()
}

func extractCodeLines(n ast.Node, source []byte) string {
	lines := n.Lines()
	if lines == nil {
		return ""
	}
	var buf strings.Builder
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		buf.Write(seg.Value(source))
	}
	return buf.String()
}

func nodeByteSpan(n ast.Node) (int, int, bool) {
	minStart := -1
	maxStop := -1
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) { // In-memory AST span scan never errors.
		if !entering {
			return ast.WalkContinue, nil
		}
		if cur.Type() == ast.TypeBlock {
			lines := cur.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				if minStart < 0 || seg.Start < minStart {
					minStart = seg.Start
				}
				if seg.Stop > maxStop {
					maxStop = seg.Stop
				}
			}
		}
		return ast.WalkContinue, nil
	})
	if minStart < 0 || maxStop <= minStart {
		return 0, 0, false
	}
	return minStart, maxStop, true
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
		slug = "section-" + ParagraphHash(NormalizeParagraph(headingText))[:8]
	}
	return slug
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	out := make([]rune, 0, maxRunes)
	for _, r := range s {
		if len(out) >= maxRunes {
			break
		}
		out = append(out, r)
	}
	return string(out)
}
