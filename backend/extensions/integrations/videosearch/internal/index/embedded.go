package index

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

const (
	embeddedMaxResults      = 200
	maxHeteronymCombos      = 8
	DefaultMaxVideoDocs     = 100000
	videoJournalCompactStep = 1024
	videoSnapFile           = "videosearch.snap.json"
	videoJournalFile        = "videosearch.journal.jsonl"
)

type embeddedVideoDoc struct {
	videoID     int64
	title       string
	description string
	tags        string
	pinyin      string
	raw         api.Projection
}

type videoJournalEntry struct {
	Op         string          `json:"op"` // "publish" | "delete"
	VideoID    int64           `json:"videoId"`
	Title      json.RawMessage `json:"title,omitempty"`
	Desc       json.RawMessage `json:"description,omitempty"`
	Tags       json.RawMessage `json:"tags,omitempty"`
}

// EmbeddedVideoIndex is a zero-config, thread-safe CJK/Pinyin video search backend
// with optional crash-safe snapshot + journal persistence and bounded resident capacity.
type EmbeddedVideoIndex struct {
	mu          sync.RWMutex
	docs        map[int64]embeddedVideoDoc
	order       []int64
	maxDocs     int
	persistDir  string
	journalOps  int
	journalFile *os.File
}

// NewEmbeddedVideoIndex constructs an in-memory CJK/Pinyin video index bounded by DefaultMaxVideoDocs
// without performing any filesystem I/O at registration time.
func NewEmbeddedVideoIndex() *EmbeddedVideoIndex {
	return &EmbeddedVideoIndex{
		docs:    make(map[int64]embeddedVideoDoc),
		maxDocs: DefaultMaxVideoDocs,
	}
}

// NewEmbeddedVideoIndexWithConfig constructs an EmbeddedVideoIndex backed by optional disk persistence under persistDir.
func NewEmbeddedVideoIndexWithConfig(persistDir string, maxDocs int) (*EmbeddedVideoIndex, error) {
	if maxDocs <= 0 {
		maxDocs = DefaultMaxVideoDocs
	}
	e := &EmbeddedVideoIndex{
		docs:       make(map[int64]embeddedVideoDoc),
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

func (e *EmbeddedVideoIndex) openPersistence() error {
	if err := os.MkdirAll(e.persistDir, 0o750); err != nil {
		return err
	}
	snapPath := filepath.Join(e.persistDir, videoSnapFile)
	if raw, err := os.ReadFile(snapPath); err == nil && len(raw) > 0 {
		var entries []videoJournalEntry
		if json.Unmarshal(raw, &entries) == nil {
			for _, ent := range entries {
				_ = e.applyProjectionLocked(api.Projection{
					VideoID:     ent.VideoID,
					Title:       ent.Title,
					Description: ent.Desc,
					Tags:        ent.Tags,
				})
			}
		}
	}
	jPath := filepath.Join(e.persistDir, videoJournalFile)
	if f, err := os.Open(jPath); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 8<<20)
		for sc.Scan() {
			var ent videoJournalEntry
			if json.Unmarshal(sc.Bytes(), &ent) != nil {
				continue
			}
			switch ent.Op {
			case "publish":
				_ = e.applyProjectionLocked(api.Projection{
					VideoID:     ent.VideoID,
					Title:       ent.Title,
					Description: ent.Desc,
					Tags:        ent.Tags,
				})
			case "delete":
				delete(e.docs, ent.VideoID)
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
	if e.journalOps >= videoJournalCompactStep {
		_ = e.compactLocked()
	}
	return nil
}

// Close flushes and closes any open persistence journal handle.
func (e *EmbeddedVideoIndex) Close(_ context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.journalFile != nil {
		f := e.journalFile
		e.journalFile = nil
		return f.Close()
	}
	return nil
}

// ExportProjections returns all active video projections for zero-downtime live engine migration.
func (e *EmbeddedVideoIndex) ExportProjections() []api.Projection {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]api.Projection, 0, len(e.docs))
	for _, d := range e.docs {
		out = append(out, api.Projection{
			VideoID:     d.raw.VideoID,
			Title:       slices.Clone(d.raw.Title),
			Description: slices.Clone(d.raw.Description),
			Tags:        slices.Clone(d.raw.Tags),
		})
	}
	return out
}

func (e *EmbeddedVideoIndex) appendJournalLocked(ent videoJournalEntry) {
	if e.journalFile == nil {
		return
	}
	raw, err := json.Marshal(ent)
	if err != nil {
		return
	}
	raw = append(raw, '\n')
	_, _ = e.journalFile.Write(raw)
	e.journalOps++
	if e.journalOps >= videoJournalCompactStep {
		_ = e.compactLocked()
	}
}

func (e *EmbeddedVideoIndex) compactLocked() error {
	if e.persistDir == "" {
		return nil
	}
	entries := make([]videoJournalEntry, 0, len(e.docs))
	for _, d := range e.docs {
		entries = append(entries, videoJournalEntry{
			Op:      "publish",
			VideoID: d.raw.VideoID,
			Title:   d.raw.Title,
			Desc:    d.raw.Description,
			Tags:    d.raw.Tags,
		})
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(e.persistDir, ".videosnap-*.tmp")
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
	snapPath := filepath.Join(e.persistDir, videoSnapFile)
	if err := os.Rename(tmpName, snapPath); err != nil {
		_ = os.Remove(tmpName) // Rename failed; existing snapshot remains intact and temp file is unused.
		return err
	}
	if e.journalFile != nil {
		_ = e.journalFile.Close() // Snapshot already persisted atomically before rotating journal file.
		jPath := filepath.Join(e.persistDir, videoJournalFile)
		if jf, openErr := os.OpenFile(jPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); openErr == nil {
			e.journalFile = jf
			e.journalOps = 0
		}
	}
	return nil
}

// CandidateReader returns a read-only view that does not expose ProjectionWriter methods.
func (e *EmbeddedVideoIndex) CandidateReader() api.CandidateReader {
	return embeddedCandidateView{idx: e}
}

// ProjectionWriter returns a write-only view that does not expose CandidateReader methods.
func (e *EmbeddedVideoIndex) ProjectionWriter() api.ProjectionWriter {
	return embeddedProjectionView{idx: e}
}

type embeddedCandidateView struct{ idx *EmbeddedVideoIndex }

func (v embeddedCandidateView) Enabled() bool { return true }
func (v embeddedCandidateView) Candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	return v.idx.candidates(ctx, in)
}

type embeddedProjectionView struct{ idx *EmbeddedVideoIndex }

func (v embeddedProjectionView) Enabled() bool { return true }
func (v embeddedProjectionView) Publish(ctx context.Context, p api.Projection) error {
	return v.idx.publish(ctx, p)
}
func (v embeddedProjectionView) Delete(ctx context.Context, id int64) error {
	return v.idx.deleteDoc(ctx, id)
}

func (e *EmbeddedVideoIndex) applyProjectionLocked(p api.Projection) error {
	title, err := decodeTextField(p.Title)
	if err != nil {
		return err
	}
	desc, err := decodeTextField(p.Description)
	if err != nil {
		return err
	}
	tags, err := decodeTagsField(p.Tags)
	if err != nil {
		return err
	}
	if _, exists := e.docs[p.VideoID]; !exists {
		for e.maxDocs > 0 && len(e.docs) >= e.maxDocs && len(e.order) > 0 {
			evictID := e.order[0]
			e.order = e.order[1:]
			if _, present := e.docs[evictID]; present {
				delete(e.docs, evictID)
				break
			}
		}
		e.order = append(e.order, p.VideoID)
	}
	e.docs[p.VideoID] = embeddedVideoDoc{
		videoID:     p.VideoID,
		title:       strings.ToLower(title),
		description: strings.ToLower(desc),
		tags:        strings.ToLower(strings.Join(tags, " ")),
		pinyin:      buildVideoPinyin(title, desc, tags),
		raw: api.Projection{
			VideoID:     p.VideoID,
			Title:       slices.Clone(p.Title),
			Description: slices.Clone(p.Description),
			Tags:        slices.Clone(p.Tags),
		},
	}
	return nil
}

func (e *EmbeddedVideoIndex) publish(ctx context.Context, p api.Projection) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.applyProjectionLocked(p); err != nil {
		return err
	}
	e.appendJournalLocked(videoJournalEntry{
		Op:      "publish",
		VideoID: p.VideoID,
		Title:   slices.Clone(p.Title),
		Desc:    slices.Clone(p.Description),
		Tags:    slices.Clone(p.Tags),
	})
	return nil
}

func (e *EmbeddedVideoIndex) deleteDoc(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.docs, id)
	e.appendJournalLocked(videoJournalEntry{Op: "delete", VideoID: id})
	e.mu.Unlock()
	return nil
}

func (e *EmbeddedVideoIndex) candidates(ctx context.Context, in api.Query) (api.Candidates, error) {
	if err := ctx.Err(); err != nil {
		return api.Candidates{}, err
	}
	kw := strings.ToLower(strings.TrimSpace(in.Keyword))
	if kw == "" {
		return api.Candidates{IDs: []int64{}}, nil
	}
	terms := tokenizeVideoQuery(kw)

	e.mu.RLock()
	type scored struct {
		id    int64
		score int
	}
	var matches []scored
	for _, doc := range e.docs {
		if sc := scoreEmbeddedVideo(doc, kw, terms); sc > 0 {
			matches = append(matches, scored{id: doc.videoID, score: sc})
		}
	}
	e.mu.RUnlock()

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].id < matches[j].id
	})
	if len(matches) > embeddedMaxResults {
		matches = matches[:embeddedMaxResults]
	}
	ids := make([]int64, 0, len(matches))
	for _, m := range matches {
		ids = append(ids, m.id)
	}
	return api.Candidates{IDs: ids}, nil
}

func scoreEmbeddedVideo(doc embeddedVideoDoc, kw string, terms []string) int {
	combined := doc.title + "\n" + doc.tags + "\n" + doc.pinyin + "\n" + doc.description
	for _, term := range terms {
		if !strings.Contains(combined, term) {
			return 0
		}
	}
	score := 0
	if strings.Contains(doc.title, kw) {
		score += 6
	}
	if strings.Contains(doc.tags, kw) {
		score += 4
	}
	if strings.Contains(doc.pinyin, kw) {
		score += 4
	}
	if strings.Contains(doc.description, kw) {
		score += 2
	}
	for _, term := range terms {
		if strings.Contains(doc.title, term) {
			score += 3
		}
		if strings.Contains(doc.tags, term) {
			score += 2
		}
		if strings.Contains(doc.pinyin, term) {
			score += 2
		}
		if strings.Contains(doc.description, term) {
			score++
		}
	}
	return score
}

func tokenizeVideoQuery(kw string) []string {
	fields := strings.Fields(kw)
	if len(fields) == 0 {
		return nil
	}
	return fields
}

func decodeTextField(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		return "", nil
	}
	var trimmed = strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	var anyVal any
	if err := json.Unmarshal(raw, &anyVal); err != nil {
		return "", err
	}
	return "", nil
}

func decodeTagsField(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var strList []string
	if err := json.Unmarshal(raw, &strList); err == nil {
		return strList, nil
	}
	var anyList []any
	if err := json.Unmarshal(raw, &anyList); err != nil {
		return nil, err
	}
	var out []string
	for _, item := range anyList {
		switch v := item.(type) {
		case string:
			if t := strings.TrimSpace(v); t != "" {
				out = append(out, t)
			}
		case map[string]any:
			for _, k := range []string{"name", "tagName", "title"} {
				if s, ok := v[k].(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
					break
				}
			}
		}
	}
	return out, nil
}

func buildVideoPinyin(title, desc string, tags []string) string {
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
					joined = expandPinyinCombos(joined, uniq, false)
					initials = expandPinyinCombos(initials, uniq, true)
				}
				for _, j := range joined {
					add(j)
				}
				for _, ini := range initials {
					if len(ini) > 1 {
						add(ini)
					}
				}
			}
			hanRun = hanRun[:0]
		}
		for _, r := range input {
			if unicode.Is(unicode.Han, r) {
				hanRun = append(hanRun, r)
			} else {
				flush()
			}
		}
		flush()
	}

	collect(title)
	collect(desc)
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

func expandPinyinCombos(prefixes, syllables []string, initialOnly bool) []string {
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
