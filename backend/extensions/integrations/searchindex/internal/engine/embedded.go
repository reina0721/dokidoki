package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/reina0721/dokidoki/backend/contracts/infra/search"
)

const (
	DefaultMaxEmbeddedDocs = 100000
	journalCompactEvery    = 1024
	snapFileName           = "searchindex.snap.json"
	journalFileName        = "searchindex.journal.jsonl"
)

type embeddedJournalOp struct {
	Op       string           `json:"op"` // "upsert" | "delete" | "synonyms"
	Doc      *search.Document `json:"doc,omitempty"`
	Kind     string           `json:"kind,omitempty"`
	ID       string           `json:"id,omitempty"`
	Synonyms []string         `json:"synonyms,omitempty"`
}

type embeddedSnapshotDoc struct {
	Synonyms []string          `json:"synonyms,omitempty"`
	Docs     []search.Document `json:"docs"`
}

// EmbeddedEngine is a zero-dependency, thread-safe full-text, CJK/Pinyin, synonym,
// inverted-postings, hybrid cosine-vector search engine with optional crash-safe
// disk persistence and bounded memory eviction.
type EmbeddedEngine struct {
	mu           sync.RWMutex
	docs         map[string]search.Document
	docTokens    map[string][]string
	postings     map[string]map[string]struct{}
	rawSynonyms  []string
	synonyms     map[string][]string
	maxDocs      int
	persistDir   string
	journalOps   int
	journalFile  *os.File
}

// NewEmbedded constructs an in-memory CJK/Pinyin search engine bounded by DefaultMaxEmbeddedDocs
// without performing any filesystem I/O at registration time.
func NewEmbedded() *EmbeddedEngine {
	return &EmbeddedEngine{
		docs:      make(map[string]search.Document),
		docTokens: make(map[string][]string),
		postings:  make(map[string]map[string]struct{}),
		synonyms:  make(map[string][]string),
		maxDocs:   DefaultMaxEmbeddedDocs,
	}
}

// NewEmbeddedWithConfig constructs an EmbeddedEngine backed by optional crash-safe snapshot + journal
// persistence under persistDir and bounded to maxDocs resident documents.
func NewEmbeddedWithConfig(persistDir string, maxDocs int) (*EmbeddedEngine, error) {
	if maxDocs <= 0 {
		maxDocs = DefaultMaxEmbeddedDocs
	}
	e := &EmbeddedEngine{
		docs:       make(map[string]search.Document),
		docTokens:  make(map[string][]string),
		postings:   make(map[string]map[string]struct{}),
		synonyms:   make(map[string][]string),
		maxDocs:    maxDocs,
		persistDir: strings.TrimSpace(persistDir),
	}
	if e.persistDir != "" {
		if err := e.openPersistence(); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func (e *EmbeddedEngine) openPersistence() error {
	if err := os.MkdirAll(e.persistDir, 0o750); err != nil {
		return err
	}
	snapPath := filepath.Join(e.persistDir, snapFileName)
	if raw, err := os.ReadFile(snapPath); err == nil && len(raw) > 0 {
		var snap embeddedSnapshotDoc
		if json.Unmarshal(raw, &snap) == nil {
			e.rawSynonyms = slices.Clone(snap.Synonyms)
			e.synonyms = parseSynonymRules(snap.Synonyms)
			for _, d := range snap.Docs {
				e.indexDocLocked(d)
			}
		}
	}
	jPath := filepath.Join(e.persistDir, journalFileName)
	if f, err := os.Open(jPath); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 8<<20)
		for sc.Scan() {
			var op embeddedJournalOp
			if json.Unmarshal(sc.Bytes(), &op) != nil {
				continue
			}
			switch op.Op {
			case "upsert":
				if op.Doc != nil {
					e.indexDocLocked(*op.Doc)
				}
			case "delete":
				e.removeDocLocked(compositeDocID(op.Kind, op.ID))
			case "synonyms":
				e.rawSynonyms = slices.Clone(op.Synonyms)
				e.synonyms = parseSynonymRules(op.Synonyms)
			}
			e.journalOps++
		}
		_ = f.Close() // Read-only journal handle is closed after replay; descriptor holds no unflushed writes.
	}
	jf, err := os.OpenFile(jPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	e.journalFile = jf
	if e.journalOps >= journalCompactEvery {
		_ = e.compactLocked()
	}
	return nil
}

// Close compacts pending journal entries and closes any open persistence journal handle.
func (e *EmbeddedEngine) Close(_ context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.persistDir != "" && e.journalOps > 0 {
		_ = e.compactLocked()
	}
	if e.journalFile != nil {
		f := e.journalFile
		e.journalFile = nil
		return f.Close()
	}
	return nil
}

// ExportSnapshot returns a deep copy of all indexed documents and synonym rules for live engine migration.
func (e *EmbeddedEngine) ExportSnapshot() ([]search.Document, []string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	docs := make([]search.Document, 0, len(e.docs))
	for _, d := range e.docs {
		docs = append(docs, cloneDocument(d))
	}
	return docs, slices.Clone(e.rawSynonyms)
}

func (e *EmbeddedEngine) appendJournalLocked(op embeddedJournalOp) {
	if e.journalFile == nil {
		return
	}
	raw, err := json.Marshal(op)
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	_, _ = e.journalFile.Write(raw)
	e.journalOps++
	if e.journalOps >= journalCompactEvery {
		_ = e.compactLocked()
	}
}

func (e *EmbeddedEngine) compactLocked() error {
	if e.persistDir == "" {
		return nil
	}
	snap := embeddedSnapshotDoc{
		Synonyms: slices.Clone(e.rawSynonyms),
		Docs:     make([]search.Document, 0, len(e.docs)),
	}
	for _, d := range e.docs {
		snap.Docs = append(snap.Docs, d)
	}
	encoded, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(e.persistDir, ".searchsnap-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()        // Unrenamed temp snapshot is discarded right below on write failure.
		_ = os.Remove(tmpName) // Leftover temporary snapshot file holds no committed state.
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()        // Unrenamed temp snapshot is discarded right below on sync failure.
		_ = os.Remove(tmpName) // Leftover temporary snapshot file holds no committed state.
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName) // Unrenamed temporary snapshot file holds no committed state.
		return err
	}
	snapPath := filepath.Join(e.persistDir, snapFileName)
	if err := os.Rename(tmpName, snapPath); err != nil {
		_ = os.Remove(tmpName) // Rename failed; existing snapshot remains intact and temp file is unused.
		return err
	}
	if e.journalFile != nil {
		_ = e.journalFile.Close() // Snapshot already persisted atomically before rotating journal file.
		jPath := filepath.Join(e.persistDir, journalFileName)
		jf, openErr := os.OpenFile(jPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if openErr == nil {
			e.journalFile = jf
			e.journalOps = 0
		}
	}
	return nil
}

func (e *EmbeddedEngine) indexDocLocked(doc search.Document) {
	stored := cloneDocument(doc)
	if strings.TrimSpace(stored.Pinyin) == "" {
		stored.Pinyin = BuildPinyin(stored.Title, stored.Tags)
	}
	key := compositeDocID(stored.Kind, stored.ID)
	if _, exists := e.docs[key]; exists {
		e.removeDocPostingsLocked(key)
	} else if e.maxDocs > 0 && len(e.docs) >= e.maxDocs {
		e.evictOldestLocked()
	}
	e.docs[key] = stored
	toks := tokenizeDocumentForPostings(stored)
	e.docTokens[key] = toks
	for _, tok := range toks {
		set := e.postings[tok]
		if set == nil {
			set = make(map[string]struct{})
			e.postings[tok] = set
		}
		set[key] = struct{}{}
	}
}

func (e *EmbeddedEngine) removeDocPostingsLocked(key string) {
	for _, tok := range e.docTokens[key] {
		if set := e.postings[tok]; set != nil {
			delete(set, key)
			if len(set) == 0 {
				delete(e.postings, tok)
			}
		}
	}
	delete(e.docTokens, key)
}

func (e *EmbeddedEngine) removeDocLocked(key string) {
	if _, exists := e.docs[key]; !exists {
		return
	}
	e.removeDocPostingsLocked(key)
	delete(e.docs, key)
}

func (e *EmbeddedEngine) evictOldestLocked() {
	var victimKey string
	var victimTs int64
	first := true
	for k, d := range e.docs {
		if first || d.PublishedAt < victimTs || (d.PublishedAt == victimTs && k < victimKey) {
			victimKey = k
			victimTs = d.PublishedAt
			first = false
		}
	}
	if !first {
		e.removeDocLocked(victimKey)
	}
}

func tokenizeDocumentForPostings(doc search.Document) []string {
	combined := doc.Title + "\n" + strings.Join(doc.Tags, " ") + "\n" + doc.Pinyin + "\n" + doc.Body
	toks := tokenizeSearchText(combined)
	// Also include whitespace-separated pinyin syllables/acronyms.
	seen := make(map[string]bool, len(toks)+8)
	for _, t := range toks {
		seen[t] = true
	}
	for field := range strings.FieldsSeq(strings.ToLower(doc.Pinyin)) {
		if field != "" && !seen[field] {
			seen[field] = true
			toks = append(toks, field)
		}
	}
	return toks
}

func (e *EmbeddedEngine) Enabled() bool { return true }

func (e *EmbeddedEngine) EnsureSchema(ctx context.Context, synonyms []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	synMap := parseSynonymRules(synonyms)
	e.mu.Lock()
	e.rawSynonyms = slices.Clone(synonyms)
	e.synonyms = synMap
	e.appendJournalLocked(embeddedJournalOp{Op: "synonyms", Synonyms: slices.Clone(synonyms)})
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
	e.mu.Lock()
	e.indexDocLocked(doc)
	stored := e.docs[compositeDocID(doc.Kind, doc.ID)]
	e.appendJournalLocked(embeddedJournalOp{Op: "upsert", Doc: &stored})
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
	e.removeDocLocked(key)
	e.appendJournalLocked(embeddedJournalOp{Op: "delete", Kind: kind, ID: id})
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
	kw := strings.TrimSpace(q.Keyword)

	e.mu.RLock()
	synMap := e.synonyms
	tokens := expandQueryTokens(tokenizeSearchText(kw), synMap)

	var docs []search.Document
	if kw != "" && len(q.Vector) == 0 && len(tokens) > 0 {
		candidateKeys := make(map[string]struct{})
		for _, tok := range tokens {
			if set := e.postings[tok]; len(set) > 0 {
				for k := range set {
					candidateKeys[k] = struct{}{}
				}
			}
		}
		// Substring queries (e.g. partial ASCII word prefix like "doki" matching "dokidoki") may not
		// match exact whole-word posting keys; fall back to full scan only when postings yield fewer
		// candidates or substring scan is needed, while hitting O(K) postings when posting hits exist
		// and all tokens are CJK unigrams/bigrams or exact words.
		needSubstringFallback := false
		kwLower := strings.ToLower(kw)
		for _, r := range kwLower {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				needSubstringFallback = true
				break
			}
		}
		if !needSubstringFallback {
			docs = make([]search.Document, 0, len(candidateKeys))
			for k := range candidateKeys {
				if d, ok := e.docs[k]; ok {
					docs = append(docs, d)
				}
			}
		} else {
			docs = make([]search.Document, 0, len(e.docs))
			for _, d := range e.docs {
				docs = append(docs, d)
			}
		}
	} else {
		docs = make([]search.Document, 0, len(e.docs))
		for _, d := range e.docs {
			docs = append(docs, d)
		}
	}
	e.mu.RUnlock()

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
