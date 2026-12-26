// Package richtext implements the bidirectional Extended GFM Markdown <-> Structured Block AST
// document pipeline: pre-parse LaTeX math protection, all 16 rich block types, persistent blockId
// anchoring, bluemonday XSS sanitization, TOC extraction, bilingual word count & reading time,
// 13-kind internal embed extraction, errata replacement, and physical trial-preview truncation.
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
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

const (
	MaxMarkdownBytes   = 1024 * 1024 // 1 MiB
	MaxASTBlocks       = 3000
	MaxMermaidBytes    = 32 * 1024 // 32 KiB
	MaxGalleryImages   = 12
	MaxEmbedRefs       = 32
	MinReadingTimeSecs = 15
	cjkWordsPerMinute  = 300.0
	latWordsPerMinute  = 220.0
	previewMaxRunes    = 80
)

var (
	ErrInvalidFormat    = errors.New("invalid article format")
	ErrEmptyContent     = errors.New("article content is empty")
	ErrContentTooLarge  = errors.New("article content exceeds size limit")
	ErrMermaidTooLarge  = errors.New("mermaid diagram exceeds 32 KiB limit")
	ErrMultiplePaywalls = errors.New("article may contain at most one paywall divider")
	ErrInvalidAST       = errors.New("invalid article AST block")
	ErrInvalidEmbed     = errors.New("invalid internal embed reference")
	ErrTooManyEmbeds    = errors.New("too many embedded references")
)

var (
	headingIDRe      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
	blockIDAttrRe    = regexp.MustCompile(`^[a-zA-Z0-9_:-]{1,80}$`)
	codeLangClassRe  = regexp.MustCompile(`^language-[a-zA-Z0-9_+#.-]{1,40}$`)
	codeLangRe       = regexp.MustCompile(`^[a-zA-Z0-9_+#.-]{0,40}$`)
	highlightLinesRe = regexp.MustCompile(`^[0-9,\s-]{0,80}$`)
	calloutKindRe    = regexp.MustCompile(`^(note|tip|important|warning|caution)$`)
	safeClassRe      = regexp.MustCompile(`^(dk-[a-z0-9-]+(\s+dk-[a-z0-9-]+)*)$`)
	embedDirective   = regexp.MustCompile(`::embed\[([a-zA-Z0-9_-]+):([a-zA-Z0-9._:-]+)(?:@([0-9]{1,6}))?\]`)
	attachDirective  = regexp.MustCompile(`::attachment\[([a-zA-Z0-9._:-]+)(?:\|([^\]]*))?\]`)
	dokidokiLinkRe   = regexp.MustCompile(`^dokidoki://(?:embed/)?([a-zA-Z0-9_-]+)/([a-zA-Z0-9._:-]+)(?:\?t=([0-9]{1,6}))?$`)
	ghAlertRe        = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]\s*(.*)$`)
	fencedAttrFileRe = regexp.MustCompile(`filename="([^"\r\n]{1,120})"`)
	fencedAttrHLRe   = regexp.MustCompile(`\{([0-9,\s-]{1,80})\}`)
	footnoteDefRe    = regexp.MustCompile(`^\[\^([a-zA-Z0-9_-]{1,32})\]:\s+(.+)$`)
	footnoteRefRe    = regexp.MustCompile(`\[\^([a-zA-Z0-9_-]{1,32})\]`)
	spoilerInlineRe  = regexp.MustCompile(`\|\|([^\|\r\n]{1,500})\|\|`)
)

// Input carries either raw Extended Markdown or structured AST blocks plus optional previous blocks
// so persistent blockIds stay anchored across edits.
type Input struct {
	Format       string
	Markdown     string
	ASTBlocks    []api.ASTBlock
	PrevBlocks   []api.ASTBlock
	EmbeddedRefs []api.EmbedRef
}

// Output contains the canonicalized, sanitized, and indexed representation of an article body.
type Output struct {
	Format              string
	Markdown            string
	ASTBlocks           []api.ASTBlock
	SanitizedHTML       string
	TOC                 []api.TOCEntry
	Paragraphs          []api.ParagraphAnchor
	PaywallAfterBlockID string
	WordCount           int
	ReadingTimeSeconds  int
	EmbeddedRefs        []api.EmbedRef
	ImageKeys           []string
	HasMath             bool
	HasCode             bool
}

// Processor holds reusable, immutable goldmark and bluemonday configurations safe for concurrent use.
type Processor struct {
	md     goldmark.Markdown
	ugc    *bluemonday.Policy
	strict *bluemonday.Policy
}

// New constructs a Processor with Extended GFM Markdown parsing and strict UGC HTML sanitization.
func New() *Processor {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(
			html.WithHardWraps(),
			html.WithXHTML(),
			html.WithUnsafe(),
		),
	)
	ugc := bluemonday.UGCPolicy()
	ugc.AllowAttrs("id").Matching(headingIDRe).OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	ugc.AllowAttrs("data-block-id").Matching(blockIDAttrRe).Globally()
	ugc.AllowAttrs("class").Matching(codeLangClassRe).OnElements("code")
	ugc.AllowAttrs("class").Matching(safeClassRe).OnElements("div", "span", "pre", "details", "summary", "hr", "sup", "figure", "figcaption")
	ugc.AllowAttrs("data-tex").OnElements("div", "span")
	ugc.AllowAttrs("data-mermaid").OnElements("div")
	ugc.AllowAttrs("data-lang", "data-filename", "data-hl").OnElements("pre")
	ugc.AllowAttrs("data-callout").Matching(calloutKindRe).OnElements("div")
	ugc.AllowAttrs("data-spoiler").OnElements("details", "span")
	ugc.AllowAttrs("data-paywall").OnElements("hr", "div")
	ugc.AllowAttrs("data-embed-kind", "data-embed-id", "data-start-seconds").OnElements("div")
	ugc.AllowAttrs("data-attachment-id").OnElements("div")
	ugc.AllowAttrs("data-fn-id").Matching(blockIDAttrRe).OnElements("sup", "div")
	ugc.AllowElements("details", "summary", "figure", "figcaption")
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

// ValidEmbedKind reports whether kind is one of the 13 supported internal embeddable entity types.
func ValidEmbedKind(kind string) bool {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "video", "moment", "article", "anthology", "collection",
		"poll", "debate", "form", "question", "answer", "visual_work", "entry", "circle":
		return true
	default:
		return false
	}
}

type mathToken struct {
	placeholder string
	tex         string
	display     bool
}

type specialBlockToken struct {
	placeholder string
	html        string
	block       api.ASTBlock
	plainText   string
}

// Process validates, compiles, sanitizes, and indexes either Extended Markdown or structured AST input.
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
		canonicalMD         string
		blocks              []api.ASTBlock
		embedRefs           []api.EmbedRef
		imageKeys           []string
		hasMath             bool
		hasCode             bool
		paywallAfterBlockID string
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
		validated, md, refs, imgs, mathFlag, codeFlag, pwAfter, err := validateAndRenderAST(in.ASTBlocks)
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
		hasMath = mathFlag
		hasCode = codeFlag
		paywallAfterBlockID = pwAfter

	default:
		return Output{}, ErrInvalidFormat
	}

	for _, r := range in.EmbeddedRefs {
		ref, err := normalizeEmbedRef(r.Kind, r.ID, r.StartSeconds)
		if err != nil {
			return Output{}, err
		}
		embedRefs = appendUniqueEmbed(embedRefs, ref)
	}

	// Pre-pass: extract container extensions (:::callout, :::details, :::paywall, ```mermaid,
	// fenced code metadata, $$...$$ display math, $...$ inline math, ||spoiler||, footnotes)
	// so GFM never mangles TeX underscores/asterisks/backslashes.
	preparedMD, mathTokens, specialTokens, preEmbeds, preHasMath, preHasCode, paywallCount, err := p.preprocessMarkdown(canonicalMD)
	if err != nil {
		return Output{}, err
	}
	if format == api.FormatMarkdown && paywallCount > 1 {
		return Output{}, ErrMultiplePaywalls
	}
	if preHasMath {
		hasMath = true
	}
	if preHasCode {
		hasCode = true
	}
	for _, ref := range preEmbeds {
		embedRefs = appendUniqueEmbed(embedRefs, ref)
	}

	specialByToken := make(map[string]specialBlockToken, len(specialTokens))
	for _, st := range specialTokens {
		specialByToken[st.placeholder] = st
	}
	mathByToken := make(map[string]mathToken, len(mathTokens))
	for _, mt := range mathTokens {
		mathByToken[mt.placeholder] = mt
	}

	restoreInlinePlain := func(raw string) string {
		s := raw
		for _, mt := range mathTokens {
			if strings.Contains(s, mt.placeholder) {
				if mt.display {
					s = strings.ReplaceAll(s, mt.placeholder, strings.Join([]string{"$$", mt.tex, "$$"}, ""))
				} else {
					s = strings.ReplaceAll(s, mt.placeholder, strings.Join([]string{"$", mt.tex, "$"}, ""))
				}
			}
		}
		return s
	}

	source := []byte(preparedMD)
	doc := p.md.Parser().Parse(text.NewReader(source))

	toc := make([]api.TOCEntry, 0)
	paragraphs := make([]api.ParagraphAnchor, 0)
	synthesizedBlocks := make([]api.ASTBlock, 0)
	slugCounts := map[string]int{}
	var plainParts []string

	// Walk all inline nodes to extract dokidoki:// embed links and inline images.
	var walkErr error
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Link:
			dest := strings.TrimSpace(string(node.Destination))
			if m := dokidokiLinkRe.FindStringSubmatch(dest); len(m) == 4 {
				startSec, _ := strconv.Atoi(m[3])
				ref, nErr := normalizeEmbedRef(m[1], m[2], startSec)
				if nErr != nil {
					walkErr = nErr
					return ast.WalkStop, nErr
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

	// Build reusable BlockID pool from previous blocks (matched by normalized content hash in order).
	prevByHash := make(map[string][]string, len(in.PrevBlocks))
	for _, pb := range in.PrevBlocks {
		if pb.ID == "" {
			continue
		}
		h := blockContentHash(pb)
		prevByHash[h] = append(prevByHash[h], pb.ID)
	}
	usedBlockIDs := make(map[string]struct{}, len(blocks)+16)
	for _, eb := range blocks {
		if eb.ID != "" {
			usedBlockIDs[eb.ID] = struct{}{}
		}
	}
	allocSynthID := func(b *api.ASTBlock, seq int) string {
		h := blockContentHash(*b)
		if pool := prevByHash[h]; len(pool) > 0 {
			cand := pool[0]
			prevByHash[h] = pool[1:]
			if _, taken := usedBlockIDs[cand]; !taken {
				usedBlockIDs[cand] = struct{}{}
				b.ID = cand
				return cand
			}
		}
		for {
			cand := "blk-" + strconv.Itoa(seq)
			if _, taken := usedBlockIDs[cand]; !taken {
				usedBlockIDs[cand] = struct{}{}
				b.ID = cand
				return cand
			}
			seq++
		}
	}

	astIdx := 0
	nextKnownBlockID := func(synth *api.ASTBlock) string {
		if format == api.FormatAST && astIdx < len(blocks) {
			id := blocks[astIdx].ID
			astIdx++
			if synth != nil {
				synth.ID = id
			}
			return id
		}
		return allocSynthID(synth, len(synthesizedBlocks)+1)
	}

	var lastNonPaywallBlockID string

	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		switch node := child.(type) {
		case *ast.Heading:
			rawText := restoreInlinePlain(p.cleanText(extractNodeText(node, source)))
			if rawText == "" {
				continue
			}
			slug := uniqueHeadingID(rawText, slugCounts)
			node.SetAttributeString("id", []byte(slug))
			sb := api.ASTBlock{Type: "heading", Level: node.Level, Text: rawText}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			toc = append(toc, api.TOCEntry{
				ID:      slug,
				BlockID: blkID,
				Level:   node.Level,
				Text:    rawText,
			})
			plainParts = append(plainParts, rawText)

		case *ast.Paragraph:
			raw := strings.TrimSpace(extractNodeText(node, source))
			if st, isSpecial := specialByToken[raw]; isSpecial {
				sb := st.block
				blkID := nextKnownBlockID(&sb)
				synthesizedBlocks = append(synthesizedBlocks, sb)
				if sb.Type == "paywall_divider" {
					if format == api.FormatMarkdown {
						paywallAfterBlockID = lastNonPaywallBlockID
					}
					continue
				}
				lastNonPaywallBlockID = blkID
				if norm := NormalizeParagraph(st.plainText); norm != "" {
					paragraphs = append(paragraphs, api.ParagraphAnchor{
						Index:   len(paragraphs),
						BlockID: blkID,
						Hash:    ParagraphHash(norm),
						Preview: truncateRunes(norm, previewMaxRunes),
					})
					plainParts = append(plainParts, norm)
				}
				continue
			}
			if mt, isDisplayMath := mathByToken[raw]; isDisplayMath && mt.display {
				sb := api.ASTBlock{Type: "math", Text: mt.tex}
				blkID := nextKnownBlockID(&sb)
				synthesizedBlocks = append(synthesizedBlocks, sb)
				lastNonPaywallBlockID = blkID
				if norm := NormalizeParagraph(mt.tex); norm != "" {
					paragraphs = append(paragraphs, api.ParagraphAnchor{
						Index:   len(paragraphs),
						BlockID: blkID,
						Hash:    ParagraphHash(norm),
						Preview: truncateRunes(norm, previewMaxRunes),
					})
				}
				continue
			}

			extracted, eErr := extractDirectiveEmbeds(raw)
			if eErr != nil {
				return Output{}, eErr
			}
			for _, ref := range extracted {
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
			stripped := embedDirective.ReplaceAllString(raw, " ")
			stripped = attachDirective.ReplaceAllString(stripped, " ")
			restored := restoreInlinePlain(p.cleanText(stripped))
			norm := NormalizeParagraph(restored)

			// Pure single-image or pure single-embed paragraphs in Markdown synthesize typed blocks.
			var sb api.ASTBlock
			if len(extracted) == 1 && norm == "" {
				sb = api.ASTBlock{
					Type:         "embed",
					EmbedKind:    extracted[0].Kind,
					EmbedID:      extracted[0].ID,
					StartSeconds: extracted[0].StartSeconds,
				}
			} else if imgNode, onlyImg := singleImageChild(node); onlyImg {
				dest := strings.TrimSpace(string(imgNode.Destination))
				alt := strings.TrimSpace(extractNodeText(imgNode, source))
				sb = api.ASTBlock{Type: "image", ImageKey: dest, Text: alt}
			} else {
				sb = api.ASTBlock{Type: "paragraph", Text: restored}
			}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.Blockquote:
			raw := restoreInlinePlain(extractNodeText(node, source))
			extracted, eErr := extractDirectiveEmbeds(raw)
			if eErr != nil {
				return Output{}, eErr
			}
			for _, ref := range extracted {
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
			stripped := embedDirective.ReplaceAllString(raw, " ")
			cleaned := strings.TrimSpace(p.cleanText(stripped))
			sb := api.ASTBlock{Type: "quote", Text: cleaned}
			if m := ghAlertRe.FindStringSubmatch(firstLine(cleaned)); len(m) == 3 {
				body := strings.TrimSpace(strings.TrimPrefix(cleaned, firstLine(cleaned)))
				if body == "" {
					body = strings.TrimSpace(m[2])
				}
				sb = api.ASTBlock{
					Type:        "callout",
					CalloutKind: strings.ToLower(m[1]),
					Title:       strings.TrimSpace(m[2]),
					Text:        body,
				}
			}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			norm := NormalizeParagraph(cleaned)
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.List:
			raw := restoreInlinePlain(extractNodeText(node, source))
			extracted, eErr := extractDirectiveEmbeds(raw)
			if eErr != nil {
				return Output{}, eErr
			}
			for _, ref := range extracted {
				embedRefs = appendUniqueEmbed(embedRefs, ref)
			}
			items, checked, listKind := extractListBlock(node, source, restoreInlinePlain, p.cleanText)
			sb := api.ASTBlock{Type: "list", ListKind: listKind, Items: items, Checked: checked}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			stripped := embedDirective.ReplaceAllString(raw, " ")
			norm := NormalizeParagraph(p.cleanText(stripped))
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.FencedCodeBlock:
			hasCode = true
			raw := strings.TrimSuffix(extractCodeLines(node, source), "\n")
			lang := strings.TrimSpace(string(node.Language(source)))
			var filename, hl string
			if node.Info != nil {
				info := string(node.Info.Segment.Value(source))
				if fm := fencedAttrFileRe.FindStringSubmatch(info); len(fm) == 2 {
					filename = strings.TrimSpace(fm[1])
				}
				if hm := fencedAttrHLRe.FindStringSubmatch(info); len(hm) == 2 {
					hl = strings.TrimSpace(hm[1])
				}
			}
			sb := api.ASTBlock{
				Type:           "code",
				Language:       lang,
				Filename:       filename,
				HighlightLines: hl,
				Text:           raw,
			}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			norm := NormalizeParagraph(raw)
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.CodeBlock:
			hasCode = true
			raw := strings.TrimSuffix(extractCodeLines(node, source), "\n")
			sb := api.ASTBlock{Type: "code", Text: raw}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			norm := NormalizeParagraph(raw)
			if norm == "" {
				continue
			}
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)

		case *ast.ThematicBreak:
			sb := api.ASTBlock{Type: "divider"}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID

		case *extast.Table:
			headers, aligns, rows := extractTableBlock(node, source, restoreInlinePlain, p.cleanText)
			sb := api.ASTBlock{
				Type:       "table",
				Headers:    headers,
				Alignments: aligns,
				Rows:       rows,
			}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			raw := restoreInlinePlain(extractNodeText(node, source))
			norm := NormalizeParagraph(p.cleanText(raw))
			if norm != "" {
				paragraphs = append(paragraphs, api.ParagraphAnchor{
					Index:   len(paragraphs),
					BlockID: blkID,
					Hash:    ParagraphHash(norm),
					Preview: truncateRunes(norm, previewMaxRunes),
				})
				plainParts = append(plainParts, norm)
			}

		default:
			raw := restoreInlinePlain(extractNodeText(node, source))
			norm := NormalizeParagraph(p.cleanText(raw))
			if norm == "" {
				continue
			}
			sb := api.ASTBlock{Type: "paragraph", Text: norm}
			blkID := nextKnownBlockID(&sb)
			synthesizedBlocks = append(synthesizedBlocks, sb)
			lastNonPaywallBlockID = blkID
			paragraphs = append(paragraphs, api.ParagraphAnchor{
				Index:   len(paragraphs),
				BlockID: blkID,
				Hash:    ParagraphHash(norm),
				Preview: truncateRunes(norm, previewMaxRunes),
			})
			plainParts = append(plainParts, norm)
		}
	}

	if format == api.FormatMarkdown {
		if len(synthesizedBlocks) > MaxASTBlocks {
			return Output{}, ErrContentTooLarge
		}
		blocks = synthesizedBlocks
	}
	if len(embedRefs) > MaxEmbedRefs {
		return Output{}, ErrTooManyEmbeds
	}

	var rendered bytes.Buffer
	if err := p.md.Renderer().Render(&rendered, source, doc); err != nil {
		return Output{}, err
	}
	htmlStr := rendered.String()

	// Substitute special block placeholders and LaTeX math placeholders with safe structured HTML,
	// then run bluemonday UGC sanitization as the final security boundary.
	for _, st := range specialTokens {
		htmlStr = strings.ReplaceAll(htmlStr, "<p>"+st.placeholder+"</p>", st.html)
		htmlStr = strings.ReplaceAll(htmlStr, st.placeholder, st.html)
	}
	for _, mt := range mathTokens {
		escaped := stdhtml.EscapeString(mt.tex)
		if mt.display {
			blockHTML := `<div class="dk-math-block" data-tex="` + escaped + `">` + escaped + `</div>`
			htmlStr = strings.ReplaceAll(htmlStr, "<p>"+mt.placeholder+"</p>", blockHTML)
			htmlStr = strings.ReplaceAll(htmlStr, mt.placeholder, blockHTML)
		} else {
			inlineHTML := `<span class="dk-math-inline" data-tex="` + escaped + `">` + escaped + `</span>`
			htmlStr = strings.ReplaceAll(htmlStr, mt.placeholder, inlineHTML)
		}
	}
	sanitized := p.ugc.Sanitize(htmlStr)

	fullPlain := strings.Join(plainParts, "\n")
	wordCount, readingSeconds := CountWordsAndReadingTime(fullPlain)

	if embedRefs == nil {
		embedRefs = []api.EmbedRef{}
	}
	if imageKeys == nil {
		imageKeys = []string{}
	}

	return Output{
		Format:              format,
		Markdown:            canonicalMD,
		ASTBlocks:           blocks,
		SanitizedHTML:       sanitized,
		TOC:                 toc,
		Paragraphs:          paragraphs,
		PaywallAfterBlockID: paywallAfterBlockID,
		WordCount:           wordCount,
		ReadingTimeSeconds:  readingSeconds,
		EmbeddedRefs:        embedRefs,
		ImageKeys:           imageKeys,
		HasMath:             hasMath,
		HasCode:             hasCode,
	}, nil
}

// TruncatePreview physically strips locked blocks, Markdown, HTML, embeds, and attachment counts
// in memory for unentitled viewers while preserving header metadata and full TOC structure.
func (p *Processor) TruncatePreview(art api.Article, defaultPreviewBlocks int, gateKind string) (api.Article, api.AccessGate) {
	if p == nil {
		p = New()
	}
	if defaultPreviewBlocks <= 0 {
		defaultPreviewBlocks = 3
	}

	srcBlocks := art.ASTBlocks
	if len(srcBlocks) == 0 && strings.TrimSpace(art.Markdown) != "" {
		if out, err := p.Process(Input{Format: api.FormatMarkdown, Markdown: art.Markdown}); err == nil {
			srcBlocks = out.ASTBlocks
		}
	}

	totalContentBlocks := 0
	paywallIdx := -1
	for i, b := range srcBlocks {
		if b.Type == "paywall_divider" {
			paywallIdx = i
			continue
		}
		totalContentBlocks++
	}

	var previewBlocks []api.ASTBlock
	if paywallIdx >= 0 {
		previewBlocks = cloneASTBlocks(srcBlocks[:paywallIdx])
	} else if len(srcBlocks) > 0 {
		maxThirtyPct := int(math.Floor(float64(len(srcBlocks)) * 0.30))
		cut := min(defaultPreviewBlocks, maxThirtyPct)
		if cut > 0 {
			previewBlocks = cloneASTBlocks(srcBlocks[:cut])
		} else {
			// Short 1..3 block article without explicit paywall_divider: expose at most 30% of the first block's text.
			first := cloneASTBlocks(srcBlocks[:1])[0]
			runes := []rune(strings.TrimSpace(first.Text))
			if len(runes) > 0 {
				take := max(1, int(math.Floor(float64(len(runes))*0.30)))
				first.Text = string(runes[:take]) + "…"
				previewBlocks = []api.ASTBlock{{
					ID:   first.ID,
					Type: "paragraph",
					Text: first.Text,
				}}
			}
		}
	}

	outArt := art
	outArt.PasswordHash = ""
	var previewWords int
	if len(previewBlocks) > 0 {
		if compiled, err := p.Process(Input{Format: api.FormatAST, ASTBlocks: previewBlocks}); err == nil {
			if art.Format == api.FormatMarkdown {
				outArt.ASTBlocks = compiled.ASTBlocks
			} else {
				outArt.ASTBlocks = compiled.ASTBlocks
			}
			outArt.Markdown = compiled.Markdown
			outArt.SanitizedHTML = compiled.SanitizedHTML
			outArt.Paragraphs = compiled.Paragraphs
			outArt.EmbeddedRefs = compiled.EmbeddedRefs
			outArt.ImageKeys = compiled.ImageKeys
			previewWords = compiled.WordCount
		} else {
			outArt.ASTBlocks = nil
			outArt.Markdown = ""
			outArt.SanitizedHTML = ""
			outArt.Paragraphs = []api.ParagraphAnchor{}
			outArt.EmbeddedRefs = []api.EmbedRef{}
			outArt.ImageKeys = []string{}
		}
	} else {
		outArt.ASTBlocks = nil
		outArt.Markdown = ""
		outArt.SanitizedHTML = ""
		outArt.Paragraphs = []api.ParagraphAnchor{}
		outArt.EmbeddedRefs = []api.EmbedRef{}
		outArt.ImageKeys = []string{}
	}
	// Preserve full TOC, total WordCount, and ReadingTimeSeconds to communicate scope before unlock.
	outArt.TOC = slices.Clone(art.TOC)

	shownCount := len(previewBlocks)
	hiddenBlocks := max(0, totalContentBlocks-shownCount)
	if paywallIdx < 0 && len(srcBlocks) > 0 && hiddenBlocks == 0 {
		hiddenBlocks = 1
	}
	hiddenWords := max(0, art.WordCount-previewWords)

	gate := api.AccessGate{
		Locked:                true,
		GateKind:              gateKind,
		RequiredTierID:        art.RequiredTierID,
		PreviewBlockCount:     shownCount,
		HiddenBlockCount:      hiddenBlocks,
		HiddenWordCount:       hiddenWords,
		HiddenAttachmentCount: art.AttachmentCount,
	}
	return outArt, gate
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

// ApplyErrata applies a suggested excerpt replacement by paragraphHash while preserving blockIds.
func (p *Processor) ApplyErrata(format, markdown string, astBlocks []api.ASTBlock, paragraphHash, originalExcerpt, suggestedExcerpt string) (Output, error) {
	return p.ApplyErrataByAnchor(format, markdown, astBlocks, "", paragraphHash, originalExcerpt, suggestedExcerpt)
}

// ApplyErrataByAnchor applies a suggested excerpt replacement targeting blockID first,
// then paragraphHash, preserving existing blockIds across the recompiled document.
func (p *Processor) ApplyErrataByAnchor(format, markdown string, astBlocks []api.ASTBlock, blockID, paragraphHash, originalExcerpt, suggestedExcerpt string) (Output, error) {
	if p == nil {
		p = New()
	}
	if originalExcerpt == "" {
		return Output{}, api.ErrErrataExcerptNotFound
	}
	targetBlock := strings.TrimSpace(blockID)
	targetHash := strings.TrimSpace(paragraphHash)

	switch strings.ToLower(strings.TrimSpace(format)) {
	case api.FormatAST:
		updated := cloneASTBlocks(astBlocks)
		replaced := false
		if targetBlock != "" {
			for i := range updated {
				if updated[i].ID == targetBlock && replaceInASTBlock(&updated[i], originalExcerpt, suggestedExcerpt) {
					replaced = true
					break
				}
			}
		}
		if !replaced && targetHash != "" {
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
			Format:     api.FormatAST,
			ASTBlocks:  updated,
			PrevBlocks: astBlocks,
		})

	default:
		nextMD, ok := p.replaceInMarkdown(markdown, astBlocks, targetBlock, targetHash, originalExcerpt, suggestedExcerpt)
		if !ok {
			return Output{}, api.ErrErrataExcerptNotFound
		}
		return p.Process(Input{
			Format:     api.FormatMarkdown,
			Markdown:   nextMD,
			PrevBlocks: astBlocks,
		})
	}
}

func (p *Processor) preprocessMarkdown(md string) (
	outMD string,
	maths []mathToken,
	specials []specialBlockToken,
	embeds []api.EmbedRef,
	hasMath bool,
	hasCode bool,
	paywallCount int,
	err error,
) {
	normalized := strings.ReplaceAll(md, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var outLines []string

	nextMathPlaceholder := func(tex string, display bool) string {
		hasMath = true
		ph := "DKMATHTK" + strconv.Itoa(len(maths)+1) + "END"
		maths = append(maths, mathToken{placeholder: ph, tex: tex, display: display})
		return ph
	}
	nextSpecialPlaceholder := func(htmlFrag string, blk api.ASTBlock, plain string) string {
		ph := "DKSPECIALTK" + strconv.Itoa(len(specials)+1) + "END"
		specials = append(specials, specialBlockToken{
			placeholder: ph,
			html:        htmlFrag,
			block:       blk,
			plainText:   plain,
		})
		return ph
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		// 1. Fenced code block (``` or ~~~), including ```mermaid.
		if fence, info, ok := parseFenceStart(trimmed); ok {
			var bodyLines []string
			closed := false
			for j := i + 1; j < len(lines); j++ {
				if isFenceClose(strings.TrimSpace(lines[j]), fence) {
					i = j
					closed = true
					break
				}
				bodyLines = append(bodyLines, lines[j])
			}
			if !closed {
				i = len(lines) - 1
			}
			body := strings.Join(bodyLines, "\n")
			langField := firstWord(info)
			if strings.EqualFold(langField, "mermaid") {
				if len(body) > MaxMermaidBytes {
					return "", nil, nil, nil, false, false, 0, ErrMermaidTooLarge
				}
				esc := stdhtml.EscapeString(body)
				ph := nextSpecialPlaceholder(
					`<div class="dk-mermaid" data-mermaid="`+esc+`"></div>`,
					api.ASTBlock{Type: "mermaid", Text: body},
					"",
				)
				outLines = append(outLines, "", ph, "")
				continue
			}
			hasCode = true
			filename := ""
			if fm := fencedAttrFileRe.FindStringSubmatch(info); len(fm) == 2 {
				filename = strings.TrimSpace(fm[1])
			}
			hl := ""
			if hm := fencedAttrHLRe.FindStringSubmatch(info); len(hm) == 2 {
				hl = strings.TrimSpace(hm[1])
			}
			if filename != "" || hl != "" {
				var attrs strings.Builder
				if langField != "" && codeLangRe.MatchString(langField) {
					attrs.WriteString(` data-lang="` + stdhtml.EscapeString(langField) + `"`)
				}
				if filename != "" {
					attrs.WriteString(` data-filename="` + stdhtml.EscapeString(filename) + `"`)
				}
				if hl != "" && highlightLinesRe.MatchString(hl) {
					attrs.WriteString(` data-hl="` + stdhtml.EscapeString(hl) + `"`)
				}
				codeClass := ""
				if langField != "" && codeLangRe.MatchString(langField) {
					codeClass = ` class="language-` + stdhtml.EscapeString(langField) + `"`
				}
				escCode := stdhtml.EscapeString(body)
				ph := nextSpecialPlaceholder(
					`<pre class="dk-code-block"`+attrs.String()+`><code`+codeClass+`>`+escCode+`</code></pre>`,
					api.ASTBlock{
						Type:           "code",
						Language:       langField,
						Filename:       filename,
						HighlightLines: hl,
						Text:           body,
					},
					body,
				)
				outLines = append(outLines, "", ph, "")
				continue
			}
			outLines = append(outLines, line)
			outLines = append(outLines, bodyLines...)
			if closed {
				outLines = append(outLines, fence)
			}
			continue
		}

		// 2. Multi-line or single-line display math $$...$$.
		if strings.HasPrefix(trimmed, "$$") {
			if len(trimmed) > 4 && strings.HasSuffix(trimmed, "$$") {
				tex := strings.TrimSpace(trimmed[2 : len(trimmed)-2])
				if tex != "" {
					outLines = append(outLines, "", nextMathPlaceholder(tex, true), "")
					continue
				}
			}
			var texLines []string
			if rest := strings.TrimSpace(trimmed[2:]); rest != "" {
				texLines = append(texLines, rest)
			}
			for j := i + 1; j < len(lines); j++ {
				jt := strings.TrimSpace(lines[j])
				if strings.HasSuffix(jt, "$$") {
					if before := strings.TrimSpace(jt[:len(jt)-2]); before != "" {
						texLines = append(texLines, before)
					}
					i = j
					break
				}
				texLines = append(texLines, lines[j])
				if j == len(lines)-1 {
					i = j
				}
			}
			tex := strings.TrimSpace(strings.Join(texLines, "\n"))
			outLines = append(outLines, "", nextMathPlaceholder(tex, true), "")
			continue
		}

		// 3. Paywall divider directive :::paywall.
		if trimmed == ":::paywall" || strings.HasPrefix(trimmed, ":::paywall ") {
			paywallCount++
			label := strings.TrimSpace(strings.TrimPrefix(trimmed, ":::paywall"))
			ph := nextSpecialPlaceholder(
				`<hr class="dk-paywall-divider" data-paywall="true" />`,
				api.ASTBlock{Type: "paywall_divider", Text: label},
				"",
			)
			outLines = append(outLines, "", ph, "")
			continue
		}

		// 4. Container blocks :::callout / :::details.
		if strings.HasPrefix(trimmed, ":::callout") || strings.HasPrefix(trimmed, ":::details") {
			isCallout := strings.HasPrefix(trimmed, ":::callout")
			header := trimmed
			var bodyLines []string
			for j := i + 1; j < len(lines); j++ {
				if strings.TrimSpace(lines[j]) == ":::" {
					i = j
					break
				}
				bodyLines = append(bodyLines, lines[j])
				if j == len(lines)-1 {
					i = j
				}
			}
			body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
			if isCallout {
				kind := extractAttr(header, "type")
				if !calloutKindRe.MatchString(kind) {
					kind = "note"
				}
				title := extractAttr(header, "title")
				titleHTML := ""
				if title != "" {
					titleHTML = `<div class="dk-callout-title">` + stdhtml.EscapeString(title) + `</div>`
				}
				ph := nextSpecialPlaceholder(
					`<div class="dk-callout" data-callout="`+kind+`">`+titleHTML+`<div class="dk-callout-body">`+stdhtml.EscapeString(body)+`</div></div>`,
					api.ASTBlock{Type: "callout", CalloutKind: kind, Title: title, Text: body},
					title+" "+body,
				)
				outLines = append(outLines, "", ph, "")
			} else {
				summary := extractAttr(header, "summary")
				if summary == "" {
					summary = "Details"
				}
				spoiler := extractAttr(header, "spoiler") == "true"
				spoilerAttr := ""
				if spoiler {
					spoilerAttr = ` data-spoiler="true"`
				}
				ph := nextSpecialPlaceholder(
					`<details class="dk-details"`+spoilerAttr+`><summary>`+stdhtml.EscapeString(summary)+`</summary><div class="dk-details-body">`+stdhtml.EscapeString(body)+`</div></details>`,
					api.ASTBlock{Type: "details", Title: summary, Spoiler: spoiler, Text: body},
					summary+" "+body,
				)
				outLines = append(outLines, "", ph, "")
			}
			continue
		}

		// 5. Standalone attachment block ::attachment[id|title].
		if am := attachDirective.FindStringSubmatch(trimmed); len(am) == 3 && am[0] == trimmed {
			attID := strings.TrimSpace(am[1])
			attTitle := strings.TrimSpace(am[2])
			ph := nextSpecialPlaceholder(
				`<div class="dk-attachment" data-attachment-id="`+stdhtml.EscapeString(attID)+`">`+stdhtml.EscapeString(attTitle)+`</div>`,
				api.ASTBlock{Type: "attachment", AttachmentID: attID, Title: attTitle},
				attTitle,
			)
			outLines = append(outLines, "", ph, "")
			continue
		}

		// 6. Footnote definition [^id]: text.
		if fm := footnoteDefRe.FindStringSubmatch(trimmed); len(fm) == 3 {
			fnID := fm[1]
			fnText := strings.TrimSpace(fm[2])
			ph := nextSpecialPlaceholder(
				`<div class="dk-fn-def" data-fn-id="`+stdhtml.EscapeString(fnID)+`">`+stdhtml.EscapeString(fnText)+`</div>`,
				api.ASTBlock{Type: "footnote_def", FootnoteID: fnID, Text: fnText},
				fnText,
			)
			outLines = append(outLines, "", ph, "")
			continue
		}

		// 7. Standalone embed directive ::embed[kind:id@sec].
		if em := embedDirective.FindStringSubmatch(trimmed); len(em) == 4 && em[0] == trimmed {
			startSec, _ := strconv.Atoi(em[3])
			ref, nErr := normalizeEmbedRef(em[1], em[2], startSec)
			if nErr != nil {
				return "", nil, nil, nil, false, false, 0, nErr
			}
			embeds = appendUniqueEmbed(embeds, ref)
			secAttr := ""
			if ref.StartSeconds > 0 {
				secAttr = ` data-start-seconds="` + strconv.Itoa(ref.StartSeconds) + `"`
			}
			ph := nextSpecialPlaceholder(
				`<div class="dk-embed" data-embed-kind="`+stdhtml.EscapeString(ref.Kind)+`" data-embed-id="`+stdhtml.EscapeString(ref.ID)+`"`+secAttr+`></div>`,
				api.ASTBlock{Type: "embed", EmbedKind: ref.Kind, EmbedID: ref.ID, StartSeconds: ref.StartSeconds},
				"",
			)
			outLines = append(outLines, "", ph, "")
			continue
		}

		// 8. Protect inline math $...$, ||spoiler||, and [^fn] outside inline backtick code spans.
		protectedLine := protectInlineConstructs(line, nextMathPlaceholder)
		outLines = append(outLines, protectedLine)
	}

	return strings.Join(outLines, "\n"), maths, specials, embeds, hasMath, hasCode, paywallCount, nil
}

func protectInlineConstructs(line string, addMath func(tex string, display bool) string) string {
	var out strings.Builder
	n := len(line)
	for i := 0; i < n; {
		// Preserve inline code spans `...` verbatim.
		if line[i] == '`' {
			ticks := 1
			for i+ticks < n && line[i+ticks] == '`' {
				ticks++
			}
			delim := line[i : i+ticks]
			end := strings.Index(line[i+ticks:], delim)
			if end >= 0 {
				spanEnd := i + ticks + end + ticks
				out.WriteString(line[i:spanEnd])
				i = spanEnd
				continue
			}
			out.WriteString(delim)
			i += ticks
			continue
		}

		// Escaped \$ literal.
		if line[i] == '\\' && i+1 < n && line[i+1] == '$' {
			out.WriteString(`\$`)
			i += 2
			continue
		}

		// Inline display math $$...$$ on a line.
		if line[i] == '$' && i+1 < n && line[i+1] == '$' {
			end := strings.Index(line[i+2:], "$$")
			if end > 0 {
				tex := strings.TrimSpace(line[i+2 : i+2+end])
				if tex != "" {
					out.WriteString(addMath(tex, true))
					i = i + 2 + end + 2
					continue
				}
			}
		}

		// Inline math $...$: opening $ followed by non-whitespace, closing $ preceded by non-whitespace/non-backslash.
		if line[i] == '$' && i+1 < n && line[i+1] != '$' && !isASCIIWhitespace(line[i+1]) {
			closeIdx := -1
			for j := i + 1; j < n; j++ {
				if line[j] == '\\' && j+1 < n {
					j++
					continue
				}
				if line[j] == '$' {
					if !isASCIIWhitespace(line[j-1]) {
						closeIdx = j
					}
					break
				}
			}
			if closeIdx > i+1 {
				tex := line[i+1 : closeIdx]
				out.WriteString(addMath(tex, false))
				i = closeIdx + 1
				continue
			}
		}

		out.WriteByte(line[i])
		i++
	}

	res := out.String()
	// Transform ||spoiler|| and [^fn] on non-table lines (avoid clobbering GFM table pipes when line starts with |).
	trimmed := strings.TrimSpace(res)
	if !strings.HasPrefix(trimmed, "|") {
		res = spoilerInlineRe.ReplaceAllStringFunc(res, func(m string) string {
			inner := m[2 : len(m)-2]
			return `<span class="dk-spoiler" data-spoiler="true">` + stdhtml.EscapeString(inner) + `</span>`
		})
	}
	res = footnoteRefRe.ReplaceAllStringFunc(res, func(m string) string {
		sub := footnoteRefRe.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		id := stdhtml.EscapeString(sub[1])
		return `<sup class="dk-fn-ref" data-fn-id="` + id + `">[` + id + `]</sup>`
	})
	return res
}

func validateAndRenderAST(in []api.ASTBlock) (
	validated []api.ASTBlock,
	markdown string,
	embeds []api.EmbedRef,
	images []string,
	hasMath bool,
	hasCode bool,
	paywallAfterBlockID string,
	err error,
) {
	validated = make([]api.ASTBlock, 0, len(in))
	var mdParts []string
	paywallCount := 0
	lastNonPaywallID := ""
	seenIDs := make(map[string]struct{}, len(in))

	for i, raw := range in {
		b := raw
		b.ID = strings.TrimSpace(b.ID)
		if b.ID == "" || !blockIDAttrRe.MatchString(b.ID) {
			b.ID = "blk-" + strconv.Itoa(i+1)
		}
		if _, dup := seenIDs[b.ID]; dup {
			b.ID = b.ID + "-" + strconv.Itoa(i+1)
		}
		seenIDs[b.ID] = struct{}{}
		b.Type = strings.ToLower(strings.TrimSpace(b.Type))

		switch b.Type {
		case "heading":
			b.Text = strings.TrimSpace(b.Text)
			if b.Level < 1 || b.Level > 6 || b.Text == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			mdParts = append(mdParts, strings.Repeat("#", b.Level)+" "+b.Text)

		case "paragraph":
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			mdParts = append(mdParts, b.Text)

		case "code":
			hasCode = true
			b.Language = strings.TrimSpace(b.Language)
			b.Filename = strings.TrimSpace(b.Filename)
			b.HighlightLines = strings.TrimSpace(b.HighlightLines)
			if !codeLangRe.MatchString(b.Language) || !highlightLinesRe.MatchString(b.HighlightLines) {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			info := b.Language
			if b.Filename != "" {
				safeFile := strings.NewReplacer(`"`, "", "\n", "", "\r", "").Replace(b.Filename)
				info = strings.TrimSpace(info + ` filename="` + safeFile + `"`)
			}
			if b.HighlightLines != "" {
				info = strings.TrimSpace(info + " {" + b.HighlightLines + "}")
			}
			mdParts = append(mdParts, "```"+info+"\n"+b.Text+"\n```")

		case "math":
			hasMath = true
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			mdParts = append(mdParts, "$$\n"+b.Text+"\n$$")

		case "table":
			if len(b.Headers) == 0 || len(b.Headers) > 32 {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			cols := len(b.Headers)
			cleanHeaders := make([]string, cols)
			cleanAligns := make([]string, cols)
			sepCells := make([]string, cols)
			for c := 0; c < cols; c++ {
				cleanHeaders[c] = sanitizeTableCell(b.Headers[c])
				al := ""
				if c < len(b.Alignments) {
					al = strings.ToLower(strings.TrimSpace(b.Alignments[c]))
				}
				switch al {
				case "center":
					cleanAligns[c] = "center"
					sepCells[c] = ":---:"
				case "right":
					cleanAligns[c] = "right"
					sepCells[c] = "---:"
				default:
					cleanAligns[c] = "left"
					sepCells[c] = ":---"
				}
			}
			b.Headers = cleanHeaders
			b.Alignments = cleanAligns
			var tableLines []string
			tableLines = append(tableLines, "| "+strings.Join(cleanHeaders, " | ")+" |")
			tableLines = append(tableLines, "| "+strings.Join(sepCells, " | ")+" |")
			cleanRows := make([][]string, 0, len(b.Rows))
			for _, row := range b.Rows {
				rCells := make([]string, cols)
				for c := 0; c < cols; c++ {
					if c < len(row) {
						rCells[c] = sanitizeTableCell(row[c])
					}
				}
				cleanRows = append(cleanRows, rCells)
				tableLines = append(tableLines, "| "+strings.Join(rCells, " | ")+" |")
			}
			b.Rows = cleanRows
			mdParts = append(mdParts, strings.Join(tableLines, "\n"))

		case "quote":
			b.Text = strings.TrimSpace(b.Text)
			b.Attribution = strings.TrimSpace(b.Attribution)
			if b.Text == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			lines := strings.Split(b.Text, "\n")
			for j := range lines {
				lines[j] = "> " + lines[j]
			}
			if b.Attribution != "" {
				lines = append(lines, "> — "+b.Attribution)
			}
			mdParts = append(mdParts, strings.Join(lines, "\n"))

		case "list":
			if len(b.Items) == 0 {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			lk := strings.ToLower(strings.TrimSpace(b.ListKind))
			if lk != "ordered" && lk != "task" {
				lk = "bullet"
			}
			b.ListKind = lk
			cleanItems := make([]string, 0, len(b.Items))
			var cleanChecked []bool
			var listLines []string
			for idx, item := range b.Items {
				trimmed := strings.TrimSpace(item)
				if trimmed == "" {
					continue
				}
				cleanItems = append(cleanItems, trimmed)
				switch lk {
				case "ordered":
					listLines = append(listLines, strconv.Itoa(len(cleanItems))+". "+trimmed)
				case "task":
					chk := idx < len(b.Checked) && b.Checked[idx]
					cleanChecked = append(cleanChecked, chk)
					box := "[ ] "
					if chk {
						box = "[x] "
					}
					listLines = append(listLines, "- "+box+trimmed)
				default:
					listLines = append(listLines, "- "+trimmed)
				}
			}
			if len(cleanItems) == 0 {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			b.Items = cleanItems
			b.Checked = cleanChecked
			mdParts = append(mdParts, strings.Join(listLines, "\n"))

		case "callout":
			ck := strings.ToLower(strings.TrimSpace(b.CalloutKind))
			if !calloutKindRe.MatchString(ck) {
				ck = "note"
			}
			b.CalloutKind = ck
			b.Title = strings.TrimSpace(b.Title)
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" && b.Title == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			safeTitle := strings.NewReplacer(`"`, "'", "\n", " ").Replace(b.Title)
			mdParts = append(mdParts, `:::callout{type="`+ck+`" title="`+safeTitle+`"}`+"\n"+b.Text+"\n:::")

		case "details":
			b.Title = strings.TrimSpace(b.Title)
			if b.Title == "" {
				b.Title = "Details"
			}
			b.Text = strings.TrimSpace(b.Text)
			bodyMD := b.Text
			if len(b.Children) > 0 {
				childValid, childMD, childRefs, childImgs, childMath, childCode, _, cErr := validateAndRenderAST(b.Children)
				if cErr != nil {
					return nil, "", nil, nil, false, false, "", cErr
				}
				b.Children = childValid
				if bodyMD != "" {
					bodyMD = bodyMD + "\n\n" + childMD
				} else {
					bodyMD = childMD
				}
				for _, cr := range childRefs {
					embeds = appendUniqueEmbed(embeds, cr)
				}
				for _, ci := range childImgs {
					if !slices.Contains(images, ci) {
						images = append(images, ci)
					}
				}
				if childMath {
					hasMath = true
				}
				if childCode {
					hasCode = true
				}
			}
			if bodyMD == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			safeSummary := strings.NewReplacer(`"`, "'", "\n", " ").Replace(b.Title)
			spStr := "false"
			if b.Spoiler {
				spStr = "true"
			}
			mdParts = append(mdParts, `:::details{summary="`+safeSummary+`" spoiler="`+spStr+`"}`+"\n"+bodyMD+"\n:::")

		case "mermaid":
			b.Text = strings.TrimSpace(b.Text)
			if b.Text == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			if len(b.Text) > MaxMermaidBytes {
				return nil, "", nil, nil, false, false, "", ErrMermaidTooLarge
			}
			mdParts = append(mdParts, "```mermaid\n"+b.Text+"\n```")

		case "image":
			b.ImageKey = strings.TrimSpace(b.ImageKey)
			b.Text = strings.TrimSpace(b.Text)
			b.Caption = strings.TrimSpace(b.Caption)
			if b.ImageKey == "" && len(b.Images) > 0 {
				b.ImageKey = strings.TrimSpace(b.Images[0].ImageKey)
				if b.Text == "" {
					b.Text = strings.TrimSpace(b.Images[0].Alt)
				}
			}
			if b.ImageKey == "" {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			if !slices.Contains(images, b.ImageKey) {
				images = append(images, b.ImageKey)
			}
			alt := strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(b.Text)
			mdParts = append(mdParts, "!["+alt+"]("+b.ImageKey+")")

		case "gallery":
			if len(b.Images) == 0 || len(b.Images) > MaxGalleryImages {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			cleanGallery := make([]api.GalleryImage, 0, len(b.Images))
			var imgLines []string
			for _, gi := range b.Images {
				gi.ImageKey = strings.TrimSpace(gi.ImageKey)
				gi.Alt = strings.TrimSpace(gi.Alt)
				gi.Caption = strings.TrimSpace(gi.Caption)
				gi.BlurHash = strings.TrimSpace(gi.BlurHash)
				if gi.ImageKey == "" {
					return nil, "", nil, nil, false, false, "", ErrInvalidAST
				}
				if !slices.Contains(images, gi.ImageKey) {
					images = append(images, gi.ImageKey)
				}
				cleanGallery = append(cleanGallery, gi)
				alt := strings.NewReplacer("[", "", "]", "", "\n", " ").Replace(gi.Alt)
				imgLines = append(imgLines, "!["+alt+"]("+gi.ImageKey+")")
			}
			b.Images = cleanGallery
			mdParts = append(mdParts, strings.Join(imgLines, "\n"))

		case "embed":
			ref, eErr := normalizeEmbedRef(b.EmbedKind, b.EmbedID, b.StartSeconds)
			if eErr != nil {
				return nil, "", nil, nil, false, false, "", eErr
			}
			b.EmbedKind = ref.Kind
			b.EmbedID = ref.ID
			b.StartSeconds = ref.StartSeconds
			embeds = appendUniqueEmbed(embeds, ref)
			if ref.StartSeconds > 0 {
				mdParts = append(mdParts, "::embed["+ref.Kind+":"+ref.ID+"@"+strconv.Itoa(ref.StartSeconds)+"]")
			} else {
				mdParts = append(mdParts, "::embed["+ref.Kind+":"+ref.ID+"]")
			}

		case "attachment":
			b.AttachmentID = strings.TrimSpace(b.AttachmentID)
			b.Title = strings.TrimSpace(b.Title)
			if b.AttachmentID == "" || !blockIDAttrRe.MatchString(b.AttachmentID) {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			if b.Title != "" {
				safeTitle := strings.NewReplacer("]", "", "\n", " ").Replace(b.Title)
				mdParts = append(mdParts, "::attachment["+b.AttachmentID+"|"+safeTitle+"]")
			} else {
				mdParts = append(mdParts, "::attachment["+b.AttachmentID+"]")
			}

		case "footnote_def":
			b.FootnoteID = strings.TrimSpace(b.FootnoteID)
			b.Text = strings.TrimSpace(b.Text)
			if b.FootnoteID == "" || b.Text == "" || !blockIDAttrRe.MatchString(b.FootnoteID) {
				return nil, "", nil, nil, false, false, "", ErrInvalidAST
			}
			mdParts = append(mdParts, "[^"+b.FootnoteID+"]: "+strings.ReplaceAll(b.Text, "\n", " "))

		case "paywall_divider":
			paywallCount++
			if paywallCount > 1 {
				return nil, "", nil, nil, false, false, "", ErrMultiplePaywalls
			}
			b.Text = strings.TrimSpace(b.Text)
			paywallAfterBlockID = lastNonPaywallID
			if b.Text != "" {
				mdParts = append(mdParts, ":::paywall "+strings.ReplaceAll(b.Text, "\n", " "))
			} else {
				mdParts = append(mdParts, ":::paywall")
			}

		case "divider":
			mdParts = append(mdParts, "---")

		default:
			return nil, "", nil, nil, false, false, "", ErrInvalidAST
		}

		if b.Type != "paywall_divider" {
			lastNonPaywallID = b.ID
		}
		validated = append(validated, b)
	}

	return validated, strings.Join(mdParts, "\n\n"), embeds, images, hasMath, hasCode, paywallAfterBlockID, nil
}

func (p *Processor) replaceInMarkdown(markdown string, prevBlocks []api.ASTBlock, targetBlock, targetHash, originalExcerpt, suggestedExcerpt string) (string, bool) {
	if targetHash == "" && targetBlock != "" {
		for _, pb := range prevBlocks {
			if pb.ID == targetBlock {
				if norm := NormalizeParagraph(p.cleanText(pb.Text)); norm != "" {
					targetHash = ParagraphHash(norm)
				}
				break
			}
		}
	}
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
	case "paragraph", "quote", "callout", "details", "footnote_def":
		raw = p.cleanText(b.Title + " " + b.Text)
	case "code", "math":
		raw = b.Text
	case "list":
		raw = p.cleanText(strings.Join(b.Items, " "))
	case "table":
		var parts []string
		parts = append(parts, b.Headers...)
		for _, r := range b.Rows {
			parts = append(parts, r...)
		}
		raw = p.cleanText(strings.Join(parts, " "))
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
	if strings.Contains(b.Title, originalExcerpt) {
		b.Title = strings.Replace(b.Title, originalExcerpt, suggestedExcerpt, 1)
		return true
	}
	for i := range b.Items {
		if strings.Contains(b.Items[i], originalExcerpt) {
			b.Items[i] = strings.Replace(b.Items[i], originalExcerpt, suggestedExcerpt, 1)
			return true
		}
	}
	for r := range b.Rows {
		for c := range b.Rows[r] {
			if strings.Contains(b.Rows[r][c], originalExcerpt) {
				b.Rows[r][c] = strings.Replace(b.Rows[r][c], originalExcerpt, suggestedExcerpt, 1)
				return true
			}
		}
	}
	for i := range b.Children {
		if replaceInASTBlock(&b.Children[i], originalExcerpt, suggestedExcerpt) {
			return true
		}
	}
	return false
}

func cloneASTBlocks(in []api.ASTBlock) []api.ASTBlock {
	if in == nil {
		return nil
	}
	out := make([]api.ASTBlock, len(in))
	for i, b := range in {
		b.Items = slices.Clone(b.Items)
		b.Checked = slices.Clone(b.Checked)
		b.Headers = slices.Clone(b.Headers)
		b.Alignments = slices.Clone(b.Alignments)
		if len(b.Rows) > 0 {
			rows := make([][]string, len(b.Rows))
			for r := range b.Rows {
				rows[r] = slices.Clone(b.Rows[r])
			}
			b.Rows = rows
		}
		b.Images = slices.Clone(b.Images)
		if len(b.Children) > 0 {
			b.Children = cloneASTBlocks(b.Children)
		}
		out[i] = b
	}
	return out
}

func blockContentHash(b api.ASTBlock) string {
	return ParagraphHash(b.Type + "\x00" + NormalizeParagraph(b.Title+" "+b.Text+" "+strings.Join(b.Items, " ")+b.ImageKey+b.EmbedKind+b.EmbedID))
}

func normalizeEmbedRef(kind, id string, startSeconds int) (api.EmbedRef, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	v := strings.TrimSpace(id)
	if !ValidEmbedKind(k) || v == "" || len(v) > 128 || startSeconds < 0 {
		return api.EmbedRef{}, ErrInvalidEmbed
	}
	if k != "video" {
		startSeconds = 0
	}
	return api.EmbedRef{Kind: k, ID: v, StartSeconds: startSeconds}, nil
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
		startSec, _ := strconv.Atoi(m[3])
		ref, err := normalizeEmbedRef(m[1], m[2], startSec)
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

func singleImageChild(p *ast.Paragraph) (*ast.Image, bool) {
	if p.ChildCount() != 1 {
		return nil, false
	}
	img, ok := p.FirstChild().(*ast.Image)
	return img, ok
}

func extractListBlock(
	list *ast.List,
	source []byte,
	restore func(string) string,
	clean func(string) string,
) (items []string, checked []bool, listKind string) {
	listKind = "bullet"
	if list.IsOrdered() {
		listKind = "ordered"
	}
	hasTask := false
	for li := list.FirstChild(); li != nil; li = li.NextSibling() {
		var isChecked bool
		var itemTask bool
		if fc := li.FirstChild(); fc != nil {
			if tc, ok := fc.FirstChild().(*extast.TaskCheckBox); ok {
				itemTask = true
				hasTask = true
				isChecked = tc.IsChecked
			}
		}
		txt := strings.TrimSpace(clean(restore(extractNodeText(li, source))))
		items = append(items, txt)
		if itemTask || hasTask {
			checked = append(checked, isChecked)
		}
	}
	if hasTask {
		listKind = "task"
		for len(checked) < len(items) {
			checked = append(checked, false)
		}
	} else {
		checked = nil
	}
	return items, checked, listKind
}

func extractTableBlock(
	tbl *extast.Table,
	source []byte,
	restore func(string) string,
	clean func(string) string,
) (headers []string, aligns []string, rows [][]string) {
	for _, a := range tbl.Alignments {
		switch a {
		case extast.AlignCenter:
			aligns = append(aligns, "center")
		case extast.AlignRight:
			aligns = append(aligns, "right")
		default:
			aligns = append(aligns, "left")
		}
	}
	for row := tbl.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, strings.TrimSpace(clean(restore(extractNodeText(cell, source)))))
		}
		if _, isHeader := row.(*extast.TableHeader); isHeader {
			headers = cells
		} else {
			rows = append(rows, cells)
		}
	}
	return headers, aligns, rows
}

func sanitizeTableCell(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ", "\r", "").Replace(strings.TrimSpace(s))
}

func parseFenceStart(trimmed string) (fence, info string, ok bool) {
	if len(trimmed) < 3 {
		return "", "", false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return "", "", false
	}
	cnt := 0
	for cnt < len(trimmed) && trimmed[cnt] == ch {
		cnt++
	}
	if cnt < 3 {
		return "", "", false
	}
	rest := strings.TrimSpace(trimmed[cnt:])
	if ch == '`' && strings.ContainsRune(rest, '`') {
		return "", "", false
	}
	return trimmed[:cnt], rest, true
}

func isFenceClose(trimmed, openFence string) bool {
	if len(trimmed) < len(openFence) || trimmed[0] != openFence[0] {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != openFence[0] {
			return false
		}
	}
	return true
}

func firstWord(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}

func extractAttr(header, key string) string {
	needle := key + `="`
	idx := strings.Index(header, needle)
	if idx < 0 {
		return ""
	}
	rest := header[idx+len(needle):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:end])
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func extractNodeText(n ast.Node, source []byte) string {
	var buf strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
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
		case *ast.RawHTML:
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
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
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
