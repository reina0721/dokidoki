package engine

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	lockFileName           = ".searchindex.lock"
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

type indexedDoc struct {
	raw          search.Document
	titleTrimmed string
	titleLower   string
	tagsLower    string
	pinyinLower  string
	pinyinTokens []string
	bodyLower    string
	phraseText   string
	searchText   string
	tokens       []string
}

// EmbeddedEngine is a zero-dependency, thread-safe and multi-process consistent full-text,
// CJK/Pinyin, synonym, inverted-postings, hybrid cosine-vector search engine with precomputed
// normalized search text, cross-process advisory file locking, incremental journal tailing,
// and bounded memory eviction.
type EmbeddedEngine struct {
	mu            sync.RWMutex
	docs          map[string]*indexedDoc
	postings      map[string]map[string]struct{}
	rawSynonyms   []string
	synonyms      map[string][]string
	maxDocs       int
	persistDir    string
	lockFile      *os.File
	snapStamp     fileStamp
	journalStamp  fileStamp
	journalOffset int64
	journalOps    int
}

// NewEmbedded constructs an in-memory CJK/Pinyin search engine bounded by DefaultMaxEmbeddedDocs
// without performing any filesystem I/O at registration time.
func NewEmbedded() *EmbeddedEngine {
	return &EmbeddedEngine{
		docs:     make(map[string]*indexedDoc),
		postings: make(map[string]map[string]struct{}),
		synonyms: make(map[string][]string),
		maxDocs:  DefaultMaxEmbeddedDocs,
	}
}

// NewEmbeddedWithConfig constructs an EmbeddedEngine backed by optional crash-safe snapshot + journal
// persistence under persistDir and bounded to maxDocs resident documents.
func NewEmbeddedWithConfig(persistDir string, maxDocs int) (*EmbeddedEngine, error) {
	if maxDocs <= 0 {
		maxDocs = DefaultMaxEmbeddedDocs
	}
	e := &EmbeddedEngine{
		docs:       make(map[string]*indexedDoc),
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

func (e *EmbeddedEngine) snapPath() string {
	return filepath.Join(e.persistDir, snapFileName)
}

func (e *EmbeddedEngine) journalPath() string {
	return filepath.Join(e.persistDir, journalFileName)
}

func (e *EmbeddedEngine) openPersistence() error {
	if err := os.MkdirAll(e.persistDir, 0o750); err != nil {
		return err
	}
	lf, err := os.OpenFile(filepath.Join(e.persistDir, lockFileName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	e.lockFile = lf

	unlock, err := lockFileExclusive(e.lockFile)
	if err != nil {
		_ = lf.Close() // Lock acquisition failed during init; release lock file handle before returning.
		e.lockFile = nil
		return err
	}
	defer unlock()

	if err := e.syncFromDiskLocked(); err != nil {
		_ = lf.Close() // Initial replay failed; release lock file handle before returning.
		e.lockFile = nil
		return err
	}
	if e.journalOps >= journalCompactEvery {
		_ = e.compactLocked()
	}
	return nil
}

func (e *EmbeddedEngine) diskChangedLocked() bool {
	if e.persistDir == "" {
		return false
	}
	snapNow := statFileStamp(e.snapPath())
	if snapNow != e.snapStamp {
		return true
	}
	jNow := statFileStamp(e.journalPath())
	if jNow.exists != e.journalStamp.exists {
		return true
	}
	if jNow.exists && (!sameFileIdentity(jNow, e.journalStamp) || jNow.size != e.journalOffset) {
		return true
	}
	return false
}

func (e *EmbeddedEngine) ensureFreshForRead() {
	if e.persistDir == "" {
		return
	}
	e.mu.RLock()
	changed := e.diskChangedLocked()
	e.mu.RUnlock()
	if !changed {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.diskChangedLocked() {
		return
	}
	unlock, err := lockFileShared(e.lockFile)
	if err != nil {
		return
	}
	defer unlock()
	_ = e.syncFromDiskLocked()
}

func (e *EmbeddedEngine) syncFromDiskLocked() error {
	if e.persistDir == "" {
		return nil
	}
	snapPath := e.snapPath()
	jPath := e.journalPath()
	snapNow := statFileStamp(snapPath)
	jNow := statFileStamp(jPath)

	needFullReload := snapNow != e.snapStamp ||
		(e.journalStamp.exists && !jNow.exists) ||
		(e.journalStamp.exists && jNow.exists && !sameFileIdentity(jNow, e.journalStamp)) ||
		(jNow.exists && jNow.size < e.journalOffset)

	if needFullReload {
		clear(e.docs)
		clear(e.postings)
		e.rawSynonyms = nil
		e.synonyms = make(map[string][]string)
		e.journalOffset = 0
		e.journalOps = 0
		if snapNow.exists && snapNow.size > 0 {
			raw, err := os.ReadFile(snapPath)
			if err != nil {
				return err
			}
			var snap embeddedSnapshotDoc
			if json.Unmarshal(raw, &snap) == nil {
				e.rawSynonyms = slices.Clone(snap.Synonyms)
				e.synonyms = parseSynonymRules(snap.Synonyms)
				for _, d := range snap.Docs {
					e.indexDocLocked(d)
				}
			}
		}
		e.snapStamp = snapNow
		e.journalStamp = fileStamp{}
	}

	if jNow.exists && jNow.size > e.journalOffset {
		f, err := os.Open(jPath)
		if err != nil {
			if os.IsNotExist(err) {
				e.journalStamp = fileStamp{}
				e.journalOffset = 0
				return nil
			}
			return err
		}
		if e.journalOffset > 0 {
			if _, err := f.Seek(e.journalOffset, io.SeekStart); err != nil {
				_ = f.Close() // Read-only journal seek failed; close descriptor immediately.
				return err
			}
		}
		reader := bufio.NewReaderSize(f, 64<<10)
		for {
			line, readErr := reader.ReadBytes('\n')
			if len(line) > 0 && line[len(line)-1] == '\n' {
				e.journalOffset += int64(len(line))
				trimmed := bytes.TrimSpace(line)
				if len(trimmed) > 0 {
					var op embeddedJournalOp
					if json.Unmarshal(trimmed, &op) == nil {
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
				}
			}
			if readErr != nil {
				if errors.Is(readErr, io.EOF) {
					break
				}
				_ = f.Close() // Read-only journal read failed; close descriptor before returning error.
				return readErr
			}
		}
		_ = f.Close() // Read-only journal handle is closed after replay; descriptor holds no unflushed writes.
	}
	if jNow.exists {
		jNow.size = e.journalOffset
		e.journalStamp = jNow
	} else {
		e.journalStamp = fileStamp{}
		e.journalOffset = 0
	}
	return nil
}

// Close syncs from disk under cross-process lock, compacts pending journal entries, and closes the lock handle.
func (e *EmbeddedEngine) Close(_ context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.persistDir != "" && e.lockFile != nil {
		if unlock, err := lockFileExclusive(e.lockFile); err == nil {
			if syncErr := e.syncFromDiskLocked(); syncErr == nil && e.journalOps > 0 {
				_ = e.compactLocked()
			}
			unlock()
		}
	}
	if e.lockFile != nil {
		lf := e.lockFile
		e.lockFile = nil
		return lf.Close()
	}
	return nil
}

// ExportSnapshot returns a deep copy of all indexed documents and synonym rules for live engine migration.
func (e *EmbeddedEngine) ExportSnapshot() ([]search.Document, []string) {
	e.ensureFreshForRead()
	e.mu.RLock()
	defer e.mu.RUnlock()
	docs := make([]search.Document, 0, len(e.docs))
	for _, d := range e.docs {
		docs = append(docs, cloneDocument(d.raw))
	}
	return docs, slices.Clone(e.rawSynonyms)
}

func (e *EmbeddedEngine) appendJournalLocked(op embeddedJournalOp) error {
	if e.persistDir == "" {
		return nil
	}
	raw, err := json.Marshal(op)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	jPath := e.journalPath()
	jf, err := os.OpenFile(jPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := jf.Write(raw); err != nil {
		_ = jf.Close() // Failed append closes descriptor before returning write error.
		return err
	}
	if err := jf.Close(); err != nil {
		return err
	}
	e.journalOffset += int64(len(raw))
	st := statFileStamp(jPath)
	st.size = e.journalOffset
	e.journalStamp = st
	e.journalOps++
	if e.journalOps >= journalCompactEvery {
		return e.compactLocked()
	}
	return nil
}

// compactLocked atomically writes a merged snapshot and rotates the journal to a fresh inode.
// Callers MUST hold e.mu.Lock(), lockFileExclusive(e.lockFile), and have run syncFromDiskLocked() first.
func (e *EmbeddedEngine) compactLocked() error {
	if e.persistDir == "" {
		return nil
	}
	keys := make([]string, 0, len(e.docs))
	for k := range e.docs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	snap := embeddedSnapshotDoc{
		Synonyms: slices.Clone(e.rawSynonyms),
		Docs:     make([]search.Document, 0, len(keys)),
	}
	for _, k := range keys {
		snap.Docs = append(snap.Docs, e.docs[k].raw)
	}
	encoded, err := json.Marshal(snap)
	if err != nil {
		return err
	}

	tmpSnap, err := os.CreateTemp(e.persistDir, ".searchsnap-*.tmp")
	if err != nil {
		return err
	}
	tmpSnapName := tmpSnap.Name()
	_ = tmpSnap.Chmod(0o600)
	if _, err := tmpSnap.Write(encoded); err != nil {
		_ = tmpSnap.Close()        // Unrenamed temp snapshot is discarded right below on write failure.
		_ = os.Remove(tmpSnapName) // Leftover temporary snapshot file holds no committed state.
		return err
	}
	if err := tmpSnap.Sync(); err != nil {
		_ = tmpSnap.Close()        // Unrenamed temp snapshot is discarded right below on sync failure.
		_ = os.Remove(tmpSnapName) // Leftover temporary snapshot file holds no committed state.
		return err
	}
	if err := tmpSnap.Close(); err != nil {
		_ = os.Remove(tmpSnapName) // Unrenamed temporary snapshot file holds no committed state.
		return err
	}

	tmpJournal, err := os.CreateTemp(e.persistDir, ".searchjournal-*.tmp")
	if err != nil {
		_ = os.Remove(tmpSnapName) // Discard uncommitted temp snapshot if journal temp creation fails.
		return err
	}
	tmpJournalName := tmpJournal.Name()
	_ = tmpJournal.Chmod(0o600)
	if err := tmpJournal.Close(); err != nil {
		_ = os.Remove(tmpSnapName)    // Discard uncommitted temp snapshot on journal temp close failure.
		_ = os.Remove(tmpJournalName) // Discard uncommitted temp journal on close failure.
		return err
	}

	snapPath := e.snapPath()
	if err := os.Rename(tmpSnapName, snapPath); err != nil {
		_ = os.Remove(tmpSnapName)    // Rename failed; existing snapshot remains intact and temp file is unused.
		_ = os.Remove(tmpJournalName) // Unused temp journal holds no state.
		return err
	}
	jPath := e.journalPath()
	if err := os.Rename(tmpJournalName, jPath); err != nil {
		_ = os.Remove(tmpJournalName) // Unused temp journal cleaned up on rename error.
		return err
	}

	e.snapStamp = statFileStamp(snapPath)
	e.journalOffset = 0
	e.journalOps = 0
	jSt := statFileStamp(jPath)
	jSt.size = 0
	e.journalStamp = jSt
	return nil
}

func buildIndexedDoc(doc search.Document) *indexedDoc {
	stored := cloneDocument(doc)
	if strings.TrimSpace(stored.Pinyin) == "" {
		stored.Pinyin = BuildPinyin(stored.Title, stored.Tags)
	}
	titleTrimmed := strings.TrimSpace(stored.Title)
	titleLower := strings.ToLower(stored.Title)
	tagsLower := strings.ToLower(strings.Join(stored.Tags, " "))
	pinyinLower := strings.ToLower(stored.Pinyin)
	pinyinTokens := strings.Fields(pinyinLower)
	bodyLower := strings.ToLower(stored.Body)
	phraseText := titleLower + "\n" + tagsLower + "\n" + bodyLower
	searchText := titleLower + "\n" + tagsLower + "\n" + pinyinLower + "\n" + bodyLower

	toks := tokenizeSearchText(searchText)
	seen := make(map[string]bool, len(toks)+len(pinyinTokens))
	for _, t := range toks {
		seen[t] = true
	}
	for _, pt := range pinyinTokens {
		if pt != "" && !seen[pt] {
			seen[pt] = true
			toks = append(toks, pt)
		}
	}

	return &indexedDoc{
		raw:          stored,
		titleTrimmed: titleTrimmed,
		titleLower:   titleLower,
		tagsLower:    tagsLower,
		pinyinLower:  pinyinLower,
		pinyinTokens: pinyinTokens,
		bodyLower:    bodyLower,
		phraseText:   phraseText,
		searchText:   searchText,
		tokens:       toks,
	}
}

func (e *EmbeddedEngine) indexDocLocked(doc search.Document) *indexedDoc {
	built := buildIndexedDoc(doc)
	key := compositeDocID(built.raw.Kind, built.raw.ID)
	if existing, exists := e.docs[key]; exists {
		e.removeDocPostingsLocked(key, existing.tokens)
	} else if e.maxDocs > 0 && len(e.docs) >= e.maxDocs {
		e.evictOldestLocked()
	}
	e.docs[key] = built
	for _, tok := range built.tokens {
		set := e.postings[tok]
		if set == nil {
			set = make(map[string]struct{})
			e.postings[tok] = set
		}
		set[key] = struct{}{}
	}
	return built
}

func (e *EmbeddedEngine) removeDocPostingsLocked(key string, toks []string) {
	for _, tok := range toks {
		if set := e.postings[tok]; set != nil {
			delete(set, key)
			if len(set) == 0 {
				delete(e.postings, tok)
			}
		}
	}
}

func (e *EmbeddedEngine) removeDocLocked(key string) {
	existing, exists := e.docs[key]
	if !exists {
		return
	}
	e.removeDocPostingsLocked(key, existing.tokens)
	delete(e.docs, key)
}

func (e *EmbeddedEngine) evictOldestLocked() {
	var victimKey string
	var victimTs int64
	first := true
	for k, d := range e.docs {
		if first || d.raw.PublishedAt < victimTs || (d.raw.PublishedAt == victimTs && k < victimKey) {
			victimKey = k
			victimTs = d.raw.PublishedAt
			first = false
		}
	}
	if !first {
		e.removeDocLocked(victimKey)
	}
}

func (e *EmbeddedEngine) Enabled() bool { return true }

func (e *EmbeddedEngine) EnsureSchema(ctx context.Context, synonyms []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	synMap := parseSynonymRules(synonyms)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.persistDir != "" {
		unlock, err := lockFileExclusive(e.lockFile)
		if err != nil {
			return err
		}
		defer unlock()
		if err := e.syncFromDiskLocked(); err != nil {
			return err
		}
	}
	e.rawSynonyms = slices.Clone(synonyms)
	e.synonyms = synMap
	return e.appendJournalLocked(embeddedJournalOp{Op: "synonyms", Synonyms: slices.Clone(synonyms)})
}

func (e *EmbeddedEngine) Upsert(ctx context.Context, doc search.Document) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(doc.Kind) == "" || strings.TrimSpace(doc.ID) == "" {
		return ErrInvalidDocument
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.persistDir != "" {
		unlock, err := lockFileExclusive(e.lockFile)
		if err != nil {
			return err
		}
		defer unlock()
		if err := e.syncFromDiskLocked(); err != nil {
			return err
		}
	}
	built := e.indexDocLocked(doc)
	stored := built.raw
	return e.appendJournalLocked(embeddedJournalOp{Op: "upsert", Doc: &stored})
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
	defer e.mu.Unlock()
	if e.persistDir != "" {
		unlock, err := lockFileExclusive(e.lockFile)
		if err != nil {
			return err
		}
		defer unlock()
		if err := e.syncFromDiskLocked(); err != nil {
			return err
		}
	}
	e.removeDocLocked(key)
	return e.appendJournalLocked(embeddedJournalOp{Op: "delete", Kind: kind, ID: id})
}

type preparedQueryFilters struct {
	query         search.Query
	kindsLower    []string
	partition     string
	subPartition  string
	phrasesLower  []string
	excludesLower []string
}

func prepareQueryFilters(q search.Query) preparedQueryFilters {
	pf := preparedQueryFilters{
		query:        q,
		partition:    strings.TrimSpace(q.Partition),
		subPartition: strings.TrimSpace(q.SubPartition),
	}
	if len(q.Kinds) > 0 {
		pf.kindsLower = make([]string, 0, len(q.Kinds))
		for _, k := range q.Kinds {
			if t := strings.ToLower(strings.TrimSpace(k)); t != "" {
				pf.kindsLower = append(pf.kindsLower, t)
			}
		}
	}
	for _, phrase := range q.ExactPhrases {
		if p := strings.ToLower(strings.TrimSpace(phrase)); p != "" {
			pf.phrasesLower = append(pf.phrasesLower, p)
		}
	}
	for _, term := range q.ExcludeTerms {
		if t := strings.ToLower(strings.TrimSpace(term)); t != "" {
			pf.excludesLower = append(pf.excludesLower, t)
		}
	}
	return pf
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
	kwLower := strings.ToLower(kw)
	pf := prepareQueryFilters(q)

	e.ensureFreshForRead()

	type scored struct {
		doc      *indexedDoc
		lexScore float64
		vecScore float64
		snippet  string
	}
	var candidates []scored

	e.mu.RLock()
	tokens := expandQueryTokens(tokenizeSearchText(kwLower), e.synonyms)

	evalDoc := func(idoc *indexedDoc) {
		if !matchesPreparedFilters(idoc.raw, pf) {
			return
		}
		if !matchesPreparedPhrasesAndExcludes(idoc, pf) {
			return
		}
		lexScore := 1.0
		snippet := ""
		if kw != "" {
			lexScore, snippet = scoreIndexedLexical(idoc, kw, kwLower, tokens)
			if lexScore <= 0 && len(q.Vector) == 0 {
				return
			}
		}
		var vecScore float64
		if len(q.Vector) > 0 && len(idoc.raw.Embedding) == len(q.Vector) {
			vecScore = cosineSimilarity(q.Vector, idoc.raw.Embedding)
		}
		if kw != "" && lexScore <= 0 && vecScore <= 0 {
			return
		}
		candidates = append(candidates, scored{
			doc:      idoc,
			lexScore: lexScore,
			vecScore: vecScore,
			snippet:  snippet,
		})
	}

	if kw != "" && len(q.Vector) == 0 && len(tokens) > 0 {
		needSubstringFallback := false
		for _, r := range kwLower {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				needSubstringFallback = true
				break
			}
		}
		if !needSubstringFallback {
			candidateKeys := make(map[string]struct{})
			for _, tok := range tokens {
				for k := range e.postings[tok] {
					candidateKeys[k] = struct{}{}
				}
			}
			for k := range candidateKeys {
				if idoc, ok := e.docs[k]; ok {
					evalDoc(idoc)
				}
			}
		} else {
			for _, idoc := range e.docs {
				evalDoc(idoc)
			}
		}
	} else {
		for _, idoc := range e.docs {
			evalDoc(idoc)
		}
	}
	e.mu.RUnlock()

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
			hits = append(hits, docToHit(c.doc.raw, fused[i], c.snippet))
		}
	} else {
		for _, c := range candidates {
			hits = append(hits, docToHit(c.doc.raw, c.lexScore, c.snippet))
		}
	}

	docByKey := make(map[string]search.Document, len(candidates))
	for _, c := range candidates {
		docByKey[compositeDocID(c.doc.raw.Kind, c.doc.raw.ID)] = c.doc.raw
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
	e.ensureFreshForRead()

	e.mu.RLock()
	type match struct {
		title string
		score float64
		views int64
	}
	var matches []match
	for _, idoc := range e.docs {
		if idoc.titleTrimmed == "" {
			continue
		}
		titleLower := strings.TrimSpace(idoc.titleLower)
		var sc float64
		switch {
		case strings.HasPrefix(titleLower, lower):
			sc = 3.0
		case strings.Contains(titleLower, lower):
			sc = 2.0
		default:
			for _, tok := range idoc.pinyinTokens {
				if strings.HasPrefix(tok, lower) {
					sc = 2.5
					break
				}
			}
		}
		if sc > 0 {
			matches = append(matches, match{title: idoc.titleTrimmed, score: sc, views: idoc.raw.Views})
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

func matchesPreparedFilters(doc search.Document, pf preparedQueryFilters) bool {
	if len(pf.kindsLower) > 0 {
		matched := false
		for _, k := range pf.kindsLower {
			if strings.EqualFold(k, doc.Kind) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	q := pf.query
	if q.AuthorUID != nil && doc.AuthorUID != *q.AuthorUID {
		return false
	}
	if pf.partition != "" && doc.Partition != pf.partition {
		return false
	}
	if pf.subPartition != "" && doc.SubPartition != pf.subPartition {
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

func matchesPreparedPhrasesAndExcludes(idoc *indexedDoc, pf preparedQueryFilters) bool {
	if len(pf.phrasesLower) == 0 && len(pf.excludesLower) == 0 {
		return true
	}
	for _, p := range pf.phrasesLower {
		if !strings.Contains(idoc.phraseText, p) {
			return false
		}
	}
	for _, t := range pf.excludesLower {
		if strings.Contains(idoc.phraseText, t) {
			return false
		}
	}
	return true
}

func scoreIndexedLexical(idoc *indexedDoc, rawKeyword, kwLower string, tokens []string) (float64, string) {
	// Fast zero-allocation negative check against precomputed searchText.
	hasAny := strings.Contains(idoc.searchText, kwLower)
	if !hasAny {
		for _, tok := range tokens {
			if strings.Contains(idoc.searchText, tok) {
				hasAny = true
				break
			}
		}
		if !hasAny {
			return 0, ""
		}
	}

	var score float64
	if strings.Contains(idoc.titleLower, kwLower) {
		score += 8.0
	}
	if strings.Contains(idoc.tagsLower, kwLower) {
		score += 5.0
	}
	if strings.Contains(idoc.pinyinLower, kwLower) {
		score += 4.0
	}
	if strings.Contains(idoc.bodyLower, kwLower) {
		score += 2.0
	}
	for _, tok := range tokens {
		if strings.Contains(idoc.titleLower, tok) {
			score += 4.0
		}
		if strings.Contains(idoc.tagsLower, tok) {
			score += 3.0
		}
		if strings.Contains(idoc.pinyinLower, tok) {
			score += 2.0
		}
		if strings.Contains(idoc.bodyLower, tok) {
			score += 1.0
		}
	}
	if score <= 0 {
		return 0, ""
	}
	snippet := buildIndexedSnippet(idoc.raw.Body, idoc.bodyLower, rawKeyword, kwLower)
	if snippet == "" {
		snippet = buildIndexedSnippet(idoc.raw.Title, idoc.titleLower, rawKeyword, kwLower)
	}
	return score, snippet
}

func buildIndexedSnippet(text, lowerText, rawNeedle, lowerNeedle string) string {
	if text == "" || lowerNeedle == "" {
		return ""
	}
	if len(text) == len(lowerText) && len(rawNeedle) == len(lowerNeedle) {
		idx := strings.Index(lowerText, lowerNeedle)
		if idx < 0 {
			return ""
		}
		matched := text[idx : idx+len(lowerNeedle)]
		return text[:idx] + "<em>" + matched + "</em>" + text[idx+len(lowerNeedle):]
	}
	return buildSnippet(text, rawNeedle)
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
