// Package diff computes structured textual diffs between article revisions using diffmatchpatch.
package diff

import (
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

// Summary aggregates character, line, and hunk counts across diff segments.
type Summary struct {
	AddedChars     int
	RemovedChars   int
	UnchangedChars int
	AddedLines     int
	RemovedLines   int
	ChangeCount    int
}

// Result describes the diff between two article revisions.
type Result struct {
	TitleChanged   bool
	SummaryChanged bool
	Segments       []Segment
	Summary        Summary
}

// Compare computes a semantic character diff between two markdown revision snapshots.
func Compare(fromTitle, fromSummary, fromMarkdown, toTitle, toSummary, toMarkdown string) Result {
	dmp := diffmatchpatch.New()
	raw := dmp.DiffMain(fromMarkdown, toMarkdown, true)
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
		TitleChanged:   fromTitle != toTitle,
		SummaryChanged: fromSummary != toSummary,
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
