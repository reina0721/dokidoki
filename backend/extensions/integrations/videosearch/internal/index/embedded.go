package index

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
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
	videoLockFile           = ".videosearch.lock"
)

type embeddedVideoDoc struct {
	videoID     int64
	title       string
	description string
	tags        string
	pinyin      string
	searchText  string
	raw         api.Projection
}

type videoJournalEntry struct {
	Op      string          `json:"op"` // "publish" | "delete"
	VideoID int64           `json:"videoId"`
	Title   json.RawMessage `json:"title,omitempty"`
	Desc    json.RawMessage `json:"description,omitempty"`
	Tags    json.RawMessage `json:"tags,omitempty"`
}

// EmbeddedVideoIndex is a zero-config, thread-safe and multi-process consistent CJK/Pinyin
// video search backend with precomputed normalized search text, cross-process advisory file
// locking, incremental journal tailing, and bounded resident capacity.
type EmbeddedVideoIndex struct {
	mu            sync.RWMutex
	docs          map[int64]embeddedVideoDoc
	order         []int64
	maxDocs       int
	persistDir    string
	lockFile      *os.File
	snapStamp     fileStamp
	journalStamp  fileStamp
	journalOffset int64
	journalOps    int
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

func (e *EmbeddedVideoIndex) snapPath() string {
	return filepath.Join(e.persistDir, videoSnapFile)
}

func (e *EmbeddedVideoIndex) journalPath() string {
	return filepath.Join(e.persistDir, videoJournalFile)
}

func (e *EmbeddedVideoIndex) openPersistence() error {
	if err := os.MkdirAll(e.persistDir, 0o750); err != nil {
		return err
	}
	lf, err := os.OpenFile(filepath.Join(e.persistDir, videoLockFile), os.O_CREATE|os.O_RDWR, 0o600)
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
	if e.journalOps >= videoJournalCompactStep {
		_ = e.compactLocked()
	}
	return nil
}

func (e *EmbeddedVideoIndex) diskChangedLocked() bool {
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

func (e *EmbeddedVideoIndex) ensureFreshForRead() {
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

func (e *EmbeddedVideoIndex) syncFromDiskLocked() error {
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
		e.order = e.order[:0]
		e.journalOffset = 0
		e.journalOps = 0
		if snapNow.exists && snapNow.size > 0 {
			raw, err := os.ReadFile(snapPath)
			if err != nil {
				return err
			}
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
					var ent videoJournalEntry
					if json.Unmarshal(trimmed, &ent) == nil {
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

// Close syncs and compacts pending journal entries under cross-process lock and closes the lock handle.
func (e *EmbeddedVideoIndex) Close(_ context.Context) error {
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

// ExportProjections returns all active video projections for zero-downtime live engine migration.
func (e *EmbeddedVideoIndex) ExportProjections() []api.Projection {
	e.ensureFreshForRead()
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

func (e *EmbeddedVideoIndex) appendJournalLocked(ent videoJournalEntry) error {
	if e.persistDir == "" {
		return nil
	}
	raw, err := json.Marshal(ent)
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
	if e.journalOps >= videoJournalCompactStep {
		return e.compactLocked()
	}
	return nil
}

// compactLocked atomically writes a merged snapshot and rotates the journal to a fresh inode.
// Callers MUST hold e.mu.Lock(), lockFileExclusive(e.lockFile), and have run syncFromDiskLocked() first.
func (e *EmbeddedVideoIndex) compactLocked() error {
	if e.persistDir == "" {
		return nil
	}
	ids := make([]int64, 0, len(e.docs))
	for id := range e.docs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	entries := make([]videoJournalEntry, 0, len(ids))
	for _, id := range ids {
		d := e.docs[id]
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

	tmpSnap, err := os.CreateTemp(e.persistDir, ".videosnap-*.tmp")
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

	tmpJournal, err := os.CreateTemp(e.persistDir, ".videojournal-*.tmp")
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
	titleLower := strings.ToLower(title)
	descLower := strings.ToLower(desc)
	tagsLower := strings.ToLower(strings.Join(tags, " "))
	pinyinLower := buildVideoPinyin(title, desc, tags)
	e.docs[p.VideoID] = embeddedVideoDoc{
		videoID:     p.VideoID,
		title:       titleLower,
		description: descLower,
		tags:        tagsLower,
		pinyin:      pinyinLower,
		searchText:  titleLower + "\n" + tagsLower + "\n" + pinyinLower + "\n" + descLower,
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
	if err := e.applyProjectionLocked(p); err != nil {
		return err
	}
	return e.appendJournalLocked(videoJournalEntry{
		Op:      "publish",
		VideoID: p.VideoID,
		Title:   slices.Clone(p.Title),
		Desc:    slices.Clone(p.Description),
		Tags:    slices.Clone(p.Tags),
	})
}

func (e *EmbeddedVideoIndex) deleteDoc(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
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
	delete(e.docs, id)
	return e.appendJournalLocked(videoJournalEntry{Op: "delete", VideoID: id})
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

	e.ensureFreshForRead()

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
	for _, term := range terms {
		if !strings.Contains(doc.searchText, term) {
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
	trimmed := strings.TrimSpace(string(raw))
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
