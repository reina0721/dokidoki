package engine

import (
	"context"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
)

// EmbeddedEngine is a zero-dependency, thread-safe in-memory full-text,
// CJK/Pinyin, synonym, filter, and hybrid cosine-vector search engine.
type EmbeddedEngine struct {
	mu       sync.RWMutex
	docs     map[string]search.Document
	synonyms map[string][]string
}

// NewEmbedded constructs an empty in-memory CJK/Pinyin search engine.
func NewEmbedded() *EmbeddedEngine {
	return &EmbeddedEngine{
		docs:     make(map[string]search.Document),
		synonyms: make(map[string][]string),
	}
}

func (e *EmbeddedEngine) Enabled() bool { return true }

func (e *EmbeddedEngine) EnsureSchema(ctx context.Context, synonyms []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	synMap := parseSynonymRules(synonyms)
	e.mu.Lock()
	e.synonyms = synMap
	e.mu.Unlock()
	return nil
}

func (e *EmbeddedEngine) Upsert(ctx context.Context, doc search.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(doc.Kind) == "" || strings.TrimSpace(doc.ID) == "" {
		return ErrInvalidDocument
	}
	stored := cloneDocument(doc)
	if strings.TrimSpace(stored.Pinyin) == "" {
		stored.Pinyin = BuildPinyin(stored.Title, stored.Tags)
	}
	key := compositeDocID(stored.Kind, stored.ID)
	e.mu.Lock()
	e.docs[key] = stored
	e.mu.Unlock()
	return nil
}

func (e *EmbeddedEngine) Delete(ctx context.Context, kind, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(kind) == "" || strings.TrimSpace(id) == "" {
		return ErrInvalidDocument
	}
	key := compositeDocID(kind, id)
	e.mu.Lock()
	delete(e.docs, key)
	e.mu.Unlock()
	return nil
}

func (e *EmbeddedEngine) Search(ctx context.Context, q search.Query) (search.SearchResult, error) {
	if err := ctx.Err(); err != nil {
		return search.SearchResult{}, err
	}
	start := time.Now()

	page := max(q.Page, 1)
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	from := (page - 1) * pageSize

	e.mu.RLock()
	docs := make([]search.Document, 0, len(e.docs))
	for _, d := range e.docs {
		docs = append(docs, d)
	}
	synMap := e.synonyms
	e.mu.RUnlock()

	kw := strings.TrimSpace(q.Keyword)
	tokens := expandQueryTokens(tokenizeSearchText(kw), synMap)

	type scored struct {
		doc      search.Document
		lexScore float64
		vecScore float64
		snippet  string
	}
	var candidates []scored

	for _, doc := range docs {
		if !matchesFilters(doc, q) {
			continue
		}
		if !matchesPhrasesAndExcludes(doc, q) {
			continue
		}
		lexScore := 1.0
		snippet := ""
		if kw != "" {
			lexScore, snippet = scoreLexical(doc, kw, tokens)
			if lexScore <= 0 && len(q.Vector) == 0 {
				continue
			}
		}
		var vecScore float64
		if len(q.Vector) > 0 && len(doc.Embedding) == len(q.Vector) {
			vecScore = cosineSimilarity(q.Vector, doc.Embedding)
		}
		if kw != "" && lexScore <= 0 && vecScore <= 0 {
			continue
		}
		candidates = append(candidates, scored{
			doc:      doc,
			lexScore: lexScore,
			vecScore: vecScore,
			snippet:  snippet,
		})
	}

	hits := make([]search.Hit, 0, len(candidates))
	if len(q.Vector) > 0 && len(candidates) > 0 {
		alpha := q.VectorAlpha
		if alpha <= 0 || alpha > 1 {
			alpha = defaultAlpha
		}
		lexOrder := make([]int, 0, len(candidates))
		vecOrder := make([]int, 0, len(candidates))
		for i, c := range candidates {
			if c.lexScore > 0 {
				lexOrder = append(lexOrder, i)
			}
			if c.vecScore > 0 {
				vecOrder = append(vecOrder, i)
			}
		}
		sort.Slice(lexOrder, func(a, b int) bool {
			return candidates[lexOrder[a]].lexScore > candidates[lexOrder[b]].lexScore
		})
		sort.Slice(vecOrder, func(a, b int) bool {
			return candidates[vecOrder[a]].vecScore > candidates[vecOrder[b]].vecScore
		})
		fused := make([]float64, len(candidates))
		for rank, idx := range lexOrder {
			fused[idx] += (1.0 - alpha) / (rrfConstantK + float64(rank+1))
		}
		for rank, idx := range vecOrder {
			fused[idx] += alpha / (rrfConstantK + float64(rank+1))
		}
		for i, c := range candidates {
			hits = append(hits, docToHit(c.doc, fused[i], c.snippet))
		}
	} else {
		for _, c := range candidates {
			hits = append(hits, docToHit(c.doc, c.lexScore, c.snippet))
		}
	}

	docByKey := make(map[string]search.Document, len(candidates))
	for _, c := range candidates {
		docByKey[compositeDocID(c.doc.Kind, c.doc.ID)] = c.doc
	}
	sortEmbeddedHits(hits, docByKey, q.SortBy)

	total := int64(len(hits))
	res := sliceSearchResult(search.SearchResult{
		Hits:   hits,
		Total:  total,
		TookMs: time.Since(start).Milliseconds(),
	}, from, pageSize)
	return res, nil
}

func (e *EmbeddedEngine) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(prefix)
	if trimmed == "" {
		return []string{}, nil
	}
	if limit <= 0 {
		limit = defaultSuggestN
	}
	if limit > maxSuggestN {
		limit = maxSuggestN
	}

	lower := strings.ToLower(trimmed)
	e.mu.RLock()
	type match struct {
		title string
		score float64
		views int64
	}
	var matches []match
	for _, doc := range e.docs {
		title := strings.TrimSpace(doc.Title)
		if title == "" {
			continue
		}
		titleLower := strings.ToLower(title)
		var sc float64
		switch {
		case strings.HasPrefix(titleLower, lower):
			sc = 3.0
		case strings.Contains(titleLower, lower):
			sc = 2.0
		default:
			for tok := range strings.FieldsSeq(strings.ToLower(doc.Pinyin)) {
				if strings.HasPrefix(tok, lower) {
					sc = 2.5
					break
				}
			}
		}
		if sc > 0 {
			matches = append(matches, match{title: title, score: sc, views: doc.Views})
		}
	}
	e.mu.RUnlock()

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].views != matches[j].views {
			return matches[i].views > matches[j].views
		}
		return matches[i].title < matches[j].title
	})

	seen := make(map[string]bool, limit)
	out := make([]string, 0, limit)
	for _, m := range matches {
		if seen[m.title] {
			continue
		}
		seen[m.title] = true
		out = append(out, m.title)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func cloneDocument(d search.Document) search.Document {
	cp := d
	if d.Tags != nil {
		cp.Tags = slices.Clone(d.Tags)
	}
	if d.Embedding != nil {
		cp.Embedding = slices.Clone(d.Embedding)
	}
	if d.Extra != nil {
		cp.Extra = maps.Clone(d.Extra)
	}
	return cp
}

func docToHit(doc search.Document, score float64, snippet string) search.Hit {
	return search.Hit{
		ID:          doc.ID,
		Kind:        doc.Kind,
		Score:       score,
		Title:       doc.Title,
		Snippet:     snippet,
		AuthorUID:   doc.AuthorUID,
		PublishedAt: doc.PublishedAt,
		Extra:       maps.Clone(doc.Extra),
	}
}

func parseSynonymRules(rules []string) map[string][]string {
	out := map[string][]string{}
	addPair := func(from, to string) {
		if from == "" || to == "" || from == to {
			return
		}
		if !slices.Contains(out[from], to) {
			out[from] = append(out[from], to)
		}
	}
	for _, line := range rules {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if left, right, ok := strings.Cut(trimmed, "=>"); ok {
			srcs := splitTerms(left)
			dsts := splitTerms(right)
			for _, s := range srcs {
				for _, d := range dsts {
					addPair(s, d)
				}
			}
			continue
		}
		terms := splitTerms(trimmed)
		for _, a := range terms {
			for _, b := range terms {
				addPair(a, b)
			}
		}
	}
	return out
}

func splitTerms(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		t := strings.ToLower(strings.TrimSpace(part))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func tokenizeSearchText(text string) []string {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return nil
	}
	seen := map[string]bool{}
	var tokens []string
	add := func(tok string) {
		if tok != "" && !seen[tok] {
			seen[tok] = true
			tokens = append(tokens, tok)
		}
	}

	var asciiBuf []rune
	var hanBuf []rune
	flushASCII := func() {
		if len(asciiBuf) > 0 {
			add(string(asciiBuf))
			asciiBuf = asciiBuf[:0]
		}
	}
	flushHan := func() {
		if len(hanBuf) == 0 {
			return
		}
		add(string(hanBuf))
		for i := range hanBuf {
			add(string(hanBuf[i]))
			if i+1 < len(hanBuf) {
				add(string(hanBuf[i : i+2]))
			}
		}
		hanBuf = hanBuf[:0]
	}

	for _, r := range lower {
		switch {
		case unicode.Is(unicode.Han, r):
			flushASCII()
			hanBuf = append(hanBuf, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushHan()
			asciiBuf = append(asciiBuf, r)
		default:
			flushASCII()
			flushHan()
		}
	}
	flushASCII()
	flushHan()
	return tokens
}

func expandQueryTokens(base []string, synMap map[string][]string) []string {
	if len(base) == 0 || len(synMap) == 0 {
		return base
	}
	seen := make(map[string]bool, len(base)*2)
	out := make([]string, 0, len(base)*2)
	add := func(tok string) {
		if tok != "" && !seen[tok] {
			seen[tok] = true
			out = append(out, tok)
		}
	}
	for _, t := range base {
		add(t)
		for _, alt := range synMap[t] {
			add(alt)
			for _, sub := range tokenizeSearchText(alt) {
				add(sub)
			}
		}
	}
	return out
}

func matchesFilters(doc search.Document, q search.Query) bool {
	if len(q.Kinds) > 0 {
		matched := false
		for _, k := range q.Kinds {
			if strings.EqualFold(strings.TrimSpace(k), doc.Kind) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if q.AuthorUID != nil && doc.AuthorUID != *q.AuthorUID {
		return false
	}
	if p := strings.TrimSpace(q.Partition); p != "" && doc.Partition != p {
		return false
	}
	if sp := strings.TrimSpace(q.SubPartition); sp != "" && doc.SubPartition != sp {
		return false
	}
	if q.HasSubtitles != nil && doc.HasSubtitles != *q.HasSubtitles {
		return false
	}
	if q.MinDuration != nil && doc.DurationSeconds < *q.MinDuration {
		return false
	}
	if q.MaxDuration != nil && doc.DurationSeconds > *q.MaxDuration {
		return false
	}
	if q.PublishedFrom != nil && doc.PublishedAt < *q.PublishedFrom {
		return false
	}
	if q.PublishedTo != nil && doc.PublishedAt > *q.PublishedTo {
		return false
	}
	return true
}

func matchesPhrasesAndExcludes(doc search.Document, q search.Query) bool {
	haystack := strings.ToLower(doc.Title + "\n" + strings.Join(doc.Tags, " ") + "\n" + doc.Body)
	for _, phrase := range q.ExactPhrases {
		p := strings.ToLower(strings.TrimSpace(phrase))
		if p != "" && !strings.Contains(haystack, p) {
			return false
		}
	}
	for _, term := range q.ExcludeTerms {
		t := strings.ToLower(strings.TrimSpace(term))
		if t != "" && strings.Contains(haystack, t) {
			return false
		}
	}
	return true
}

func scoreLexical(doc search.Document, rawKeyword string, tokens []string) (float64, string) {
	titleLower := strings.ToLower(doc.Title)
	tagsLower := strings.ToLower(strings.Join(doc.Tags, " "))
	pinyinLower := strings.ToLower(doc.Pinyin)
	bodyLower := strings.ToLower(doc.Body)
	kwLower := strings.ToLower(rawKeyword)

	var score float64
	if strings.Contains(titleLower, kwLower) {
		score += 8.0
	}
	if strings.Contains(tagsLower, kwLower) {
		score += 5.0
	}
	if strings.Contains(pinyinLower, kwLower) {
		score += 4.0
	}
	if strings.Contains(bodyLower, kwLower) {
		score += 2.0
	}
	for _, tok := range tokens {
		if strings.Contains(titleLower, tok) {
			score += 4.0
		}
		if strings.Contains(tagsLower, tok) {
			score += 3.0
		}
		if strings.Contains(pinyinLower, tok) {
			score += 2.0
		}
		if strings.Contains(bodyLower, tok) {
			score += 1.0
		}
	}
	if score <= 0 {
		return 0, ""
	}
	snippet := buildSnippet(doc.Body, rawKeyword)
	if snippet == "" {
		snippet = buildSnippet(doc.Title, rawKeyword)
	}
	return score, snippet
}

func buildSnippet(text, needle string) string {
	if text == "" || needle == "" {
		return ""
	}
	lowerText := strings.ToLower(text)
	lowerNeedle := strings.ToLower(needle)
	idx := strings.Index(lowerText, lowerNeedle)
	if idx < 0 {
		return ""
	}
	matched := text[idx : idx+len(lowerNeedle)]
	return text[:idx] + "<em>" + matched + "</em>" + text[idx+len(lowerNeedle):]
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, normA, normB float64
	for i := range a {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		normA += fa * fa
		normB += fb * fb
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

func sortEmbeddedHits(hits []search.Hit, docs map[string]search.Document, sortBy string) {
	sort.Slice(hits, func(i, j int) bool {
		di := docs[compositeDocID(hits[i].Kind, hits[i].ID)]
		dj := docs[compositeDocID(hits[j].Kind, hits[j].ID)]
		switch strings.ToLower(strings.TrimSpace(sortBy)) {
		case "views":
			if di.Views != dj.Views {
				return di.Views > dj.Views
			}
			if di.PublishedAt != dj.PublishedAt {
				return di.PublishedAt > dj.PublishedAt
			}
		case "latest":
			if di.PublishedAt != dj.PublishedAt {
				return di.PublishedAt > dj.PublishedAt
			}
		case "danmaku":
			if di.DanmakuCount != dj.DanmakuCount {
				return di.DanmakuCount > dj.DanmakuCount
			}
			if di.PublishedAt != dj.PublishedAt {
				return di.PublishedAt > dj.PublishedAt
			}
		case "favorites":
			if di.FavoriteCount != dj.FavoriteCount {
				return di.FavoriteCount > dj.FavoriteCount
			}
			if di.PublishedAt != dj.PublishedAt {
				return di.PublishedAt > dj.PublishedAt
			}
		default:
			if hits[i].Score != hits[j].Score {
				return hits[i].Score > hits[j].Score
			}
			if di.PublishedAt != dj.PublishedAt {
				return di.PublishedAt > dj.PublishedAt
			}
		}
		return hits[i].ID < hits[j].ID
	})
}
