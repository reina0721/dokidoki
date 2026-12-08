// Package diff computes structured semantic textual diffs between wiki revisions
// and edit proposals using diffmatchpatch.
package diff

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

const (
	OpEqual  = "equal"
	OpInsert = "insert"
	OpDelete = "delete"
)

// Segment is one contiguous unchanged, inserted, or deleted text run.
type Segment struct {
	Op   string
	Text string
}

// Summary aggregates character, line, and change-hunk counts across diff segments.
type Summary struct {
	AddedChars     int
	RemovedChars   int
	UnchangedChars int
	AddedLines     int
	RemovedLines   int
	ChangeCount    int
}

// Snapshot carries the comparable fields of one wiki revision or proposal.
type Snapshot struct {
	Title        string
	Summary      string
	Aliases      []string
	TagIDs       []int64
	BodyMarkdown string
}

// Result describes the semantic diff between two wiki snapshots.
type Result struct {
	TitleChanged   bool
	SummaryChanged bool
	AliasesChanged bool
	TagsChanged    bool
	Segments       []Segment
	Summary        Summary
}

// Compare computes a semantic character diff between two wiki snapshots.
func Compare(from, to Snapshot) Result {
	dmp := diffmatchpatch.New()
	raw := dmp.DiffMain(from.BodyMarkdown, to.BodyMarkdown, true)
	cleaned := dmp.DiffCleanupSemantic(raw)

	segments := make([]Segment, 0, len(cleaned))
	var summary Summary
	for _, d := range cleaned {
		if d.Text == "" {
			continue
		}
		chars := utf8.RuneCountInString(d.Text)
		lines := countChangedLines(d.Text)
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			segments = append(segments, Segment{Op: OpEqual, Text: d.Text})
			summary.UnchangedChars += chars
		case diffmatchpatch.DiffInsert:
			segments = append(segments, Segment{Op: OpInsert, Text: d.Text})
			summary.AddedChars += chars
			summary.AddedLines += lines
			summary.ChangeCount++
		case diffmatchpatch.DiffDelete:
			segments = append(segments, Segment{Op: OpDelete, Text: d.Text})
			summary.RemovedChars += chars
			summary.RemovedLines += lines
			summary.ChangeCount++
		}
	}

	return Result{
		TitleChanged:   from.Title != to.Title,
		SummaryChanged: from.Summary != to.Summary,
		AliasesChanged: !slices.Equal(from.Aliases, to.Aliases),
		TagsChanged:    !slices.Equal(from.TagIDs, to.TagIDs),
		Segments:       segments,
		Summary:        summary,
	}
}

func countChangedLines(text string) int {
	if text == "" {
		return 0
	}
	trimmed := strings.TrimSuffix(text, "\n")
	if trimmed == "" {
		return strings.Count(text, "\n")
	}
	return strings.Count(trimmed, "\n") + 1
}
