package index

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"

	"github.com/reina0721/dokidoki/backend/extensions/integrations/videosearch/api"
)

const (
	embeddedMaxResults = 200
	maxHeteronymCombos = 8
)

type embeddedVideoDoc struct {
	videoID     int64
	title       string
	description string
	tags        string
	pinyin      string
}

// EmbeddedVideoIndex is a zero-config, thread-safe in-memory CJK/Pinyin video search backend.
type EmbeddedVideoIndex struct {
	mu   sync.RWMutex
	docs map[int64]embeddedVideoDoc
}

// NewEmbeddedVideoIndex constructs an empty in-memory CJK/Pinyin video index.
func NewEmbeddedVideoIndex() *EmbeddedVideoIndex {
	return &EmbeddedVideoIndex{
		docs: make(map[int64]embeddedVideoDoc),
	}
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

func (e *EmbeddedVideoIndex) publish(ctx context.Context, p api.Projection) error {
	if err := ctx.Err(); err != nil {
		return err
	}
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
	doc := embeddedVideoDoc{
		videoID:     p.VideoID,
		title:       strings.ToLower(title),
		description: strings.ToLower(desc),
		tags:        strings.ToLower(strings.Join(tags, " ")),
		pinyin:      buildVideoPinyin(title, desc, tags),
	}
	e.mu.Lock()
	e.docs[p.VideoID] = doc
	e.mu.Unlock()
	return nil
}

func (e *EmbeddedVideoIndex) deleteDoc(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.docs, id)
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
	// Match ES simple_query_string default_operator: "and" across whitespace-separated terms.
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
	// Validate JSON syntax even if non-string JSON value was provided.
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
