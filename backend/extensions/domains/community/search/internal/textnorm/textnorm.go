// Package textnorm implements CJK Traditional-to-Simplified variant normalization,
// pinyin indexing, synonym expansion, Levenshtein spell-check suggestions, local
// lexical scoring, snippet extraction, cosine similarity, and Reciprocal Rank Fusion.
package textnorm

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agnivade/levenshtein"
	"github.com/mozillazg/go-pinyin"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/api"
	"github.com/siongui/gojianfan"
)

const (
	maxHeteronymCombos = 8
	DefaultRRFK        = 60.0
)

// Normalize trims whitespace, folds full-width ASCII variants, converts Traditional
// Chinese to Simplified Chinese (T2S), collapses internal runs of whitespace, and lowercases.
func Normalize(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	simplified := gojianfan.T2S(trimmed)
	var b strings.Builder
	b.Grow(len(simplified))
	prevSpace := false
	for _, r := range simplified {
		if r >= 0xFF01 && r <= 0xFF5E {
			r -= 0xFEE0
		} else if r == 0x3000 {
			r = ' '
		}
		if unicode.IsSpace(r) {
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(unicode.ToLower(r))
	}
	return strings.TrimSpace(b.String())
}

// BuildPinyin derives space-separated syllables, joined full pinyin, and pinyin initials
// for Han characters in title and tags after Traditional-to-Simplified normalization.
func BuildPinyin(title string, tags []string) string {
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	args.Heteronym = true

	seen := map[string]bool{}
	var tokens []string
	add := func(tok string) {
		tok = strings.ToLower(strings.TrimSpace(tok))
		if tok == "" || seen[tok] {
			return
		}
		seen[tok] = true
		tokens = append(tokens, tok)
	}

	collect := func(input string) {
		normalized := gojianfan.T2S(input)
		var hanRun []rune
		flush := func() {
			if len(hanRun) == 0 {
				return
			}
			matrix := pinyin.Pinyin(string(hanRun), args)
			if len(matrix) > 0 {
				joined := []string{""}
				initials := []string{""}
				for _, alts := range matrix {
					uniq := uniqueNonEmpty(alts)
					if len(uniq) == 0 {
						continue
					}
					for _, syl := range uniq {
						add(syl)
					}
					joined = expandCombos(joined, uniq, false)
					initials = expandCombos(initials, uniq, true)
				}
				for _, j := range joined {
					if j != "" {
						add(j)
					}
				}
				for _, ini := range initials {
					if len(ini) > 1 {
						add(ini)
					}
				}
			}
			hanRun = hanRun[:0]
		}
		for _, r := range normalized {
			if unicode.Is(unicode.Han, r) {
				hanRun = append(hanRun, r)
			} else {
				flush()
			}
		}
		flush()
	}

	collect(title)
	for _, tag := range tags {
		collect(tag)
	}

	return strings.Join(tokens, " ")
}

func uniqueNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func expandCombos(prefixes, syllables []string, initialOnly bool) []string {
	out := make([]string, 0, min(len(prefixes)*len(syllables), maxHeteronymCombos))
	seen := make(map[string]bool, maxHeteronymCombos)
	for _, p := range prefixes {
		for _, syl := range syllables {
			part := syl
			if initialOnly {
				part = syl[:1]
			}
			next := p + part
			if seen[next] {
				continue
			}
			seen[next] = true
			out = append(out, next)
			if len(out) >= maxHeteronymCombos {
				return out
			}
		}
	}
	return out
}

// FormatSynonymLines serializes enabled synonym groups into comma-separated index rules.
func FormatSynonymLines(groups []api.SynonymGroup) []string {
	var lines []string
	for _, g := range groups {
		if !g.Enabled {
			continue
		}
		seen := map[string]bool{}
		var clean []string
		for _, term := range g.Terms {
			t := strings.TrimSpace(term)
			if t == "" {
				continue
			}
			norm := Normalize(t)
			if norm == "" || seen[norm] {
				continue
			}
			seen[norm] = true
			clean = append(clean, t)
			if norm != strings.ToLower(t) && !seen["raw:"+norm] {
				seen["raw:"+norm] = true
				clean = append(clean, norm)
			}
		}
		if len(clean) >= 2 {
			lines = append(lines, strings.Join(clean, ", "))
		}
	}
	return lines
}

// ExpandTermWithSynonyms returns the normalized term plus all active synonym peers.
func ExpandTermWithSynonyms(term string, groups []api.SynonymGroup) []string {
	norm := Normalize(term)
	if norm == "" {
		return nil
	}
	seen := map[string]bool{norm: true}
	out := []string{norm}
	for _, g := range groups {
		if !g.Enabled {
			continue
		}
		matched := false
		peers := g.NormalizedTerms
		if len(peers) == 0 {
			for _, t := range g.Terms {
				if nt := Normalize(t); nt != "" {
					peers = append(peers, nt)
				}
			}
		}
		for _, p := range peers {
			if p == norm {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		for _, p := range peers {
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// Tokenize extracts normalized lexical search terms (ASCII words and contiguous CJK segments).
func Tokenize(raw string) []string {
	norm := Normalize(raw)
	if norm == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(tok string) {
		if tok != "" && !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}

	for _, field := range strings.Fields(norm) {
		add(field)
		var latin []rune
		var han []rune
		flushLatin := func() {
			if len(latin) > 0 {
				add(string(latin))
				latin = latin[:0]
			}
		}
		flushHan := func() {
			if len(han) > 0 {
				add(string(han))
				if len(han) > 2 {
					for i := 0; i+1 < len(han); i++ {
						add(string(han[i : i+2]))
					}
				}
				han = han[:0]
			}
		}
		for _, r := range field {
			switch {
			case unicode.Is(unicode.Han, r):
				flushLatin()
				han = append(han, r)
			case unicode.IsLetter(r) || unicode.IsDigit(r):
				flushHan()
				latin = append(latin, r)
			default:
				flushLatin()
				flushHan()
			}
		}
		flushLatin()
		flushHan()
	}
	return out
}

// LexicalScore evaluates a local SearchDocument against parsed query constraints and
// returns a relevance score and whether the document satisfies all mandatory predicates.
func LexicalScore(
	doc api.SearchDocument,
	keyword string,
	exactPhrases []string,
	excludeTerms []string,
	topics []string,
	synonyms []api.SynonymGroup,
) (float64, bool) {
	normTitle := doc.NormalizedTitle
	if normTitle == "" {
		normTitle = Normalize(doc.Title)
	}
	normBody := doc.NormalizedBody
	if normBody == "" {
		normBody = Normalize(doc.Body)
	}
	normPinyin := strings.ToLower(strings.TrimSpace(doc.Pinyin))
	if normPinyin == "" && (doc.Title != "" || len(doc.Tags) > 0) {
		normPinyin = BuildPinyin(doc.Title, doc.Tags)
	}
	normTags := make([]string, 0, len(doc.Tags))
	for _, tag := range doc.Tags {
		if nt := Normalize(tag); nt != "" {
			normTags = append(normTags, nt)
		}
	}
	normTopics := make([]string, 0, len(doc.Topics))
	for _, tp := range doc.Topics {
		if nt := Normalize(tp); nt != "" {
			normTopics = append(normTopics, nt)
		}
	}
	tagsJoined := strings.Join(normTags, " ")
	topicsJoined := strings.Join(normTopics, " ")
	combined := normTitle + " " + normBody + " " + tagsJoined + " " + topicsJoined
	shortCodeLower := strings.ToLower(strings.TrimSpace(doc.ShortCode))
	idLower := strings.ToLower(strings.TrimSpace(doc.ID))

	// 1. Mandatory exclusions (-term).
	for _, ex := range excludeTerms {
		nex := Normalize(ex)
		if nex == "" {
			continue
		}
		if strings.Contains(combined, nex) {
			return 0, false
		}
	}

	// 2. Mandatory exact phrases ("exact phrase").
	phraseScore := 0.0
	for _, ph := range exactPhrases {
		nph := Normalize(ph)
		if nph == "" {
			continue
		}
		inTitle := strings.Contains(normTitle, nph)
		inBody := strings.Contains(normBody, nph)
		inTags := strings.Contains(tagsJoined, nph)
		if !inTitle && !inBody && !inTags {
			return 0, false
		}
		if inTitle {
			phraseScore += 6.0
		}
		if inTags {
			phraseScore += 3.5
		}
		if inBody {
			phraseScore += 2.5
		}
	}

	// 3. Mandatory #topic tags.
	topicScore := 0.0
	for _, tp := range topics {
		ntp := Normalize(tp)
		if ntp == "" {
			continue
		}
		matchedTopic := false
		for _, dt := range normTopics {
			if dt == ntp || strings.Contains(dt, ntp) {
				matchedTopic = true
				topicScore += 5.0
				break
			}
		}
		if !matchedTopic {
			for _, dt := range normTags {
				if dt == ntp || strings.Contains(dt, ntp) {
					matchedTopic = true
					topicScore += 4.0
					break
				}
			}
		}
		if !matchedTopic && (strings.Contains(normTitle, ntp) || strings.Contains(normBody, ntp)) {
			matchedTopic = true
			topicScore += 2.0
		}
		if !matchedTopic {
			return 0, false
		}
	}

	// 4. Free-text keyword + synonym + pinyin scoring.
	normKw := Normalize(keyword)
	if normKw == "" {
		base := 1.0 + phraseScore + topicScore + math.Log1p(float64(max(doc.Views, 0)))*0.05 + doc.HotScore*0.01
		return base, true
	}

	score := phraseScore + topicScore
	if normTitle == normKw {
		score += 14.0
	} else if strings.Contains(normTitle, normKw) {
		score += 8.0
	}
	if shortCodeLower != "" && shortCodeLower == normKw || idLower != "" && idLower == normKw {
		score += 12.0
	}

	// Whole-query synonym match.
	for _, peer := range ExpandTermWithSynonyms(normKw, synonyms) {
		if peer == normKw {
			continue
		}
		if strings.Contains(normTitle, peer) {
			score += 6.0
		} else if strings.Contains(tagsJoined, peer) {
			score += 4.0
		} else if strings.Contains(normBody, peer) {
			score += 2.5
		}
	}

	// Pinyin full/prefix match when query is ASCII letters.
	if isASCIIAlpha(normKw) && normPinyin != "" {
		for _, pyTok := range strings.Fields(normPinyin) {
			if pyTok == normKw {
				score += 5.0
				break
			}
			if strings.HasPrefix(pyTok, normKw) {
				score += 3.0
				break
			}
		}
	}

	// Per-field token scoring with synonym expansion.
	fields := strings.Fields(normKw)
	matchedFields := 0
	for _, f := range fields {
		variants := ExpandTermWithSynonyms(f, synonyms)
		fieldMatched := false
		for _, v := range variants {
			weight := 1.0
			if v != f {
				weight = 0.75
			}
			if strings.Contains(normTitle, v) {
				score += 4.0 * weight
				fieldMatched = true
			}
			if strings.Contains(tagsJoined, v) {
				score += 3.0 * weight
				fieldMatched = true
			}
			if strings.Contains(normBody, v) {
				score += 1.5 * weight
				fieldMatched = true
			}
			if isASCIIAlpha(v) && normPinyin != "" && hasPinyinPrefix(normPinyin, v) {
				score += 2.5 * weight
				fieldMatched = true
			}
		}
		if fieldMatched {
			matchedFields++
		}
	}

	if score <= phraseScore+topicScore {
		return 0, false
	}
	if len(fields) > 1 && matchedFields == len(fields) {
		score += 2.5
	}
	score += math.Log1p(float64(max(doc.Views, 0)))*0.05 + doc.HotScore*0.01
	return score, true
}

func isASCIIAlpha(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func hasPinyinPrefix(pinyinField, prefix string) bool {
	for _, tok := range strings.Fields(pinyinField) {
		if strings.HasPrefix(tok, prefix) {
			return true
		}
	}
	return false
}

// ExtractSnippet extracts a bounded preview snippet around the first matching keyword or phrase.
func ExtractSnippet(title, body, keyword string, exactPhrases []string, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = 160
	}
	source := strings.TrimSpace(body)
	if source == "" {
		source = strings.TrimSpace(title)
	}
	if source == "" {
		return ""
	}
	runes := []rune(source)
	if len(runes) <= maxRunes {
		return source
	}

	normSource := Normalize(source)
	targets := make([]string, 0, len(exactPhrases)+2)
	for _, ph := range exactPhrases {
		if nph := Normalize(ph); nph != "" {
			targets = append(targets, nph)
		}
	}
	if nkw := Normalize(keyword); nkw != "" {
		targets = append(targets, nkw)
		targets = append(targets, strings.Fields(nkw)...)
	}

	matchRunePos := -1
	for _, t := range targets {
		if idx := strings.Index(normSource, t); idx >= 0 {
			matchRunePos = utf8.RuneCountInString(normSource[:idx])
			break
		}
	}
	if matchRunePos < 0 {
		return string(runes[:maxRunes]) + "..."
	}

	start := max(matchRunePos-maxRunes/3, 0)
	end := start + maxRunes
	if end > len(runes) {
		end = len(runes)
		start = max(end-maxRunes, 0)
	}
	prefix := ""
	suffix := ""
	if start > 0 {
		prefix = "..."
	}
	if end < len(runes) {
		suffix = "..."
	}
	return prefix + string(runes[start:end]) + suffix
}

// CosineSimilarity computes cosine similarity between two equal-length vectors.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa := float64(a[i])
		fb := float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA <= 0 || normB <= 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// RankedItem identifies one scored item in a lexical or vector ranking list.
type RankedItem struct {
	Key   string
	Score float64
}

// FusedItem captures the Reciprocal Rank Fusion score combining lexical and vector signals.
type FusedItem struct {
	Key          string
	Score        float64
	LexicalScore float64
	VectorScore  float64
	LexicalRank  int
	VectorRank   int
}

// FuseRRF merges lexical and vector rankings via weighted Reciprocal Rank Fusion:
//
//	score = (1 - alpha) * lexRRF + alpha * vecRRF
//
// where rrf(rank) = 1 / (k + rank) for 1-based rank.
func FuseRRF(lexical []RankedItem, vector []RankedItem, alpha float64, k float64) []FusedItem {
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	if k <= 0 {
		k = DefaultRRFK
	}
	entries := make(map[string]*FusedItem, len(lexical)+len(vector))
	for i, item := range lexical {
		rank := i + 1
		rrf := 1.0 / (k + float64(rank))
		e, ok := entries[item.Key]
		if !ok {
			e = &FusedItem{Key: item.Key}
			entries[item.Key] = e
		}
		e.LexicalRank = rank
		e.LexicalScore = item.Score
		e.Score += (1.0 - alpha) * rrf
	}
	for i, item := range vector {
		rank := i + 1
		rrf := 1.0 / (k + float64(rank))
		e, ok := entries[item.Key]
		if !ok {
			e = &FusedItem{Key: item.Key}
			entries[item.Key] = e
		}
		e.VectorRank = rank
		e.VectorScore = item.Score
		e.Score += alpha * rrf
	}
	out := make([]FusedItem, 0, len(entries))
	for _, e := range entries {
		out = append(out, *e)
	}
	slices.SortFunc(out, func(a, b FusedItem) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		if a.VectorScore != b.VectorScore {
			if a.VectorScore > b.VectorScore {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

// SuggestCandidate represents a scored autocomplete entry.
type SuggestCandidate struct {
	Text   string
	Source string // "index", "hot", "document"
	Score  float64
}

// BuildSuggestions produces ranked prefix and pinyin-prefix autocomplete suggestions
// by merging external index suggestions, active hot-board terms, and local documents.
func BuildSuggestions(
	prefix string,
	external []string,
	hotTerms []api.HotTerm,
	docs []api.SearchDocument,
	limit int,
) []SuggestCandidate {
	if limit <= 0 {
		limit = 10
	}
	normPrefix := Normalize(prefix)
	if normPrefix == "" {
		return nil
	}
	alphaPrefix := isASCIIAlpha(normPrefix)

	seen := map[string]bool{}
	var out []SuggestCandidate
	add := func(text, source string, score float64) {
		clean := strings.TrimSpace(text)
		norm := Normalize(clean)
		if clean == "" || norm == "" || seen[norm] {
			return
		}
		seen[norm] = true
		out = append(out, SuggestCandidate{
			Text:   clean,
			Source: source,
			Score:  score,
		})
	}

	// 1. External search index suggestions (highest base priority).
	for i, s := range external {
		add(s, "index", 1000.0-float64(i))
	}

	// 2. Active non-blocked hot search terms matching prefix or pinyin prefix.
	for _, ht := range hotTerms {
		if ht.Blocked {
			continue
		}
		display := strings.TrimSpace(ht.DisplayQuery)
		if display == "" {
			display = ht.NormalizedQuery
		}
		normHot := Normalize(display)
		if strings.HasPrefix(normHot, normPrefix) {
			add(display, "hot", 500.0+ht.Score)
			continue
		}
		if alphaPrefix {
			py := BuildPinyin(display, nil)
			if hasPinyinPrefix(py, normPrefix) {
				add(display, "hot", 450.0+ht.Score)
			}
		}
	}

	// 3. Local indexed search-documents matching title, tag, or pinyin prefix.
	for _, doc := range docs {
		normTitle := doc.NormalizedTitle
		if normTitle == "" {
			normTitle = Normalize(doc.Title)
		}
		if strings.HasPrefix(normTitle, normPrefix) {
			add(doc.Title, "document", 300.0+math.Log1p(float64(max(doc.Views, 0)))+doc.HotScore)
		} else if strings.Contains(normTitle, normPrefix) {
			add(doc.Title, "document", 220.0+math.Log1p(float64(max(doc.Views, 0)))+doc.HotScore)
		} else if alphaPrefix {
			py := strings.ToLower(strings.TrimSpace(doc.Pinyin))
			if py == "" {
				py = BuildPinyin(doc.Title, doc.Tags)
			}
			if hasPinyinPrefix(py, normPrefix) {
				add(doc.Title, "document", 260.0+math.Log1p(float64(max(doc.Views, 0)))+doc.HotScore)
			}
		}
		for _, tag := range doc.Tags {
			nt := Normalize(tag)
			if strings.HasPrefix(nt, normPrefix) {
				add(tag, "document", 240.0+math.Log1p(float64(max(doc.Views, 0))))
			} else if alphaPrefix && hasPinyinPrefix(BuildPinyin(tag, nil), normPrefix) {
				add(tag, "document", 210.0+math.Log1p(float64(max(doc.Views, 0))))
			}
		}
	}

	slices.SortFunc(out, func(a, b SuggestCandidate) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Text, b.Text)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// DidYouMean computes the closest spelling correction from vocabulary using
// Levenshtein edit distance (github.com/agnivade/levenshtein).
// Returns ("", 0) if query matches an existing candidate exactly or no candidate
// is within maxDistance edits.
func DidYouMean(query string, vocabulary []string, maxDistance int) (string, int) {
	normQuery := Normalize(query)
	if normQuery == "" || utf8.RuneCountInString(normQuery) < 2 {
		return "", 0
	}
	if maxDistance <= 0 {
		maxDistance = 2
	}
	// Tighter threshold for short 2-3 rune queries to avoid spurious corrections.
	if qLen := utf8.RuneCountInString(normQuery); qLen <= 3 && maxDistance > 1 {
		maxDistance = 1
	}

	bestTerm := ""
	bestDist := maxDistance + 1
	bestLenDiff := math.MaxInt

	seen := map[string]bool{}
	for _, raw := range vocabulary {
		clean := strings.TrimSpace(raw)
		normCand := Normalize(clean)
		if normCand == "" || seen[normCand] {
			continue
		}
		seen[normCand] = true
		if normCand == normQuery {
			return "", 0
		}
		dist := levenshtein.ComputeDistance(normQuery, normCand)
		if dist <= 0 || dist > maxDistance {
			continue
		}
		lenDiff := utf8.RuneCountInString(normCand) - utf8.RuneCountInString(normQuery)
		if lenDiff < 0 {
			lenDiff = -lenDiff
		}
		if dist < bestDist ||
			(dist == bestDist && lenDiff < bestLenDiff) ||
			(dist == bestDist && lenDiff == bestLenDiff && clean < bestTerm) {
			bestTerm = clean
			bestDist = dist
			bestLenDiff = lenDiff
		}
	}

	if bestTerm == "" {
		return "", 0
	}
	return bestTerm, bestDist
}
