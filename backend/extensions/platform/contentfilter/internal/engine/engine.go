package engine

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	ahocorasick "github.com/BobuSumisu/aho-corasick"
	"github.com/reina0721/dokidoki/backend/contracts/infra/contentfilter"
	"github.com/siongui/gojianfan"
	"golang.org/x/text/unicode/norm"
)

const defaultMaskReplacement = "***"

type compiledRule struct {
	word        string
	action      contentfilter.Action
	category    string
	replacement string
}

type snapshot struct {
	trie    *ahocorasick.Trie
	entries [][]compiledRule
}

// Engine implements both contentfilter.Checker and contentfilter.Reloader
// using an atomic immutable snapshot for lock-free concurrent reads.
type Engine struct {
	snap atomic.Pointer[snapshot]
}

// New constructs an empty content-filter engine that allows all text until Reload is called.
func New() *Engine {
	e := &Engine{}
	e.snap.Store(&snapshot{})
	return e
}

// Reload compiles rules into a new immutable Aho-Corasick automaton and swaps
// it atomically without blocking in-flight Check calls.
func (e *Engine) Reload(rules []contentfilter.Rule) {
	if len(rules) == 0 {
		e.snap.Store(&snapshot{})
		return
	}
	patternIdx := make(map[string]int, len(rules))
	patterns := make([]string, 0, len(rules))
	entries := make([][]compiledRule, 0, len(rules))

	for _, r := range rules {
		if r.Action.Severity() <= 0 {
			continue
		}
		pat := normalizePattern(r.Word)
		if pat == "" {
			continue
		}
		repl := r.Replacement
		if repl == "" {
			repl = defaultMaskReplacement
		}
		cr := compiledRule{
			word:        r.Word,
			action:      r.Action,
			category:    r.Category,
			replacement: repl,
		}
		if idx, exists := patternIdx[pat]; exists {
			entries[idx] = append(entries[idx], cr)
			continue
		}
		patternIdx[pat] = len(patterns)
		patterns = append(patterns, pat)
		entries = append(entries, []compiledRule{cr})
	}

	if len(patterns) == 0 {
		e.snap.Store(&snapshot{})
		return
	}

	builder := ahocorasick.NewTrieBuilder()
	for _, pat := range patterns {
		builder.AddString(pat)
	}
	e.snap.Store(&snapshot{
		trie:    builder.Build(),
		entries: entries,
	})
}

type byteSpan struct {
	start int
	end   int
}

type maskSpan struct {
	start       int
	end         int
	replacement string
}

// Check normalizes text against evasion variants, matches all active rules in O(N),
// returns the highest-severity action, and masks any ActionMask spans cleanly in original text.
func (e *Engine) Check(_ context.Context, text string) contentfilter.Decision {
	if text == "" {
		return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
	}
	snap := e.snap.Load()
	if snap == nil || snap.trie == nil {
		return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
	}

	normBytes, origSpans := normalizeWithMap(text)
	if len(normBytes) == 0 {
		return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
	}

	matches := snap.trie.Match(normBytes)
	if len(matches) == 0 {
		return contentfilter.Decision{Action: contentfilter.ActionAllow, Sanitized: text}
	}

	highest := contentfilter.ActionAllow
	seenWords := make(map[string]struct{})
	seenCats := make(map[string]struct{})
	var matchedWords []string
	var categories []string
	var masks []maskSpan

	for _, m := range matches {
		pid := int(m.Pattern())
		if pid < 0 || pid >= len(snap.entries) {
			continue
		}
		startByte := int(m.Pos())
		endByte := startByte + len(m.Match())
		if startByte < 0 || endByte <= startByte || endByte > len(origSpans) {
			continue
		}
		origStart := origSpans[startByte].start
		origEnd := origSpans[endByte-1].end

		for _, rule := range snap.entries[pid] {
			if rule.action.Severity() > highest.Severity() {
				highest = rule.action
			}
			if rule.word != "" {
				if _, ok := seenWords[rule.word]; !ok {
					seenWords[rule.word] = struct{}{}
					matchedWords = append(matchedWords, rule.word)
				}
			}
			if rule.category != "" {
				if _, ok := seenCats[rule.category]; !ok {
					seenCats[rule.category] = struct{}{}
					categories = append(categories, rule.category)
				}
			}
			if rule.action == contentfilter.ActionMask {
				masks = append(masks, maskSpan{
					start:       origStart,
					end:         origEnd,
					replacement: rule.replacement,
				})
			}
		}
	}

	sanitized := text
	if len(masks) > 0 {
		sanitized = applyMasks(text, masks)
	}
	return contentfilter.Decision{
		Action:       highest,
		Sanitized:    sanitized,
		MatchedWords: matchedWords,
		Categories:   categories,
	}
}

func isStrippedRune(r rune) bool {
	return unicode.IsSpace(r) ||
		unicode.IsPunct(r) ||
		unicode.IsSymbol(r) ||
		unicode.IsControl(r) ||
		unicode.In(r, unicode.Cf)
}

func normalizeRuneChunk(r rune) string {
	s := norm.NFKC.String(string(r))
	s = gojianfan.T2S(s)
	return strings.ToLower(s)
}

func normalizePattern(word string) string {
	normBytes, _ := normalizeWithMap(word)
	return string(normBytes)
}

func normalizeWithMap(text string) ([]byte, []byteSpan) {
	normBytes := make([]byte, 0, len(text))
	spans := make([]byteSpan, 0, len(text))
	var enc [utf8.UTFMax]byte

	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		orig := byteSpan{start: i, end: i + size}
		i += size

		chunk := normalizeRuneChunk(r)
		for _, nr := range chunk {
			if isStrippedRune(nr) {
				continue
			}
			n := utf8.EncodeRune(enc[:], nr)
			normBytes = append(normBytes, enc[:n]...)
			for range n {
				spans = append(spans, orig)
			}
		}
	}
	return normBytes, spans
}

func applyMasks(text string, spans []maskSpan) string {
	slices.SortFunc(spans, func(a, b maskSpan) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})

	merged := make([]maskSpan, 0, len(spans))
	for _, s := range spans {
		if len(merged) == 0 {
			merged = append(merged, s)
			continue
		}
		last := &merged[len(merged)-1]
		if s.start < last.end {
			if s.end > last.end {
				last.end = s.end
			}
			continue
		}
		merged = append(merged, s)
	}

	var b strings.Builder
	b.Grow(len(text))
	cursor := 0
	for _, s := range merged {
		if s.start > cursor {
			b.WriteString(text[cursor:s.start])
		}
		b.WriteString(s.replacement)
		cursor = s.end
	}
	if cursor < len(text) {
		b.WriteString(text[cursor:])
	}
	return b.String()
}
