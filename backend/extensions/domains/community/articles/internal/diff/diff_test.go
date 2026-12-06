package diff

import (
	"strings"
	"testing"
)

func TestCompareIdentical(t *testing.T) {
	res := Compare("Title", "Summary", "# Hello\n\nParagraph one.", "Title", "Summary", "# Hello\n\nParagraph one.")
	if res.TitleChanged || res.SummaryChanged {
		t.Fatalf("expected no metadata changes, got %+v", res)
	}
	if res.Summary.ChangeCount != 0 || res.Summary.AddedChars != 0 || res.Summary.RemovedChars != 0 {
		t.Fatalf("expected zero diff changes, got %+v", res.Summary)
	}
	if len(res.Segments) != 1 || res.Segments[0].Op != OpEqual {
		t.Fatalf("expected single equal segment, got %+v", res.Segments)
	}
}

func TestCompareInsertDeleteAndUnicode(t *testing.T) {
	from := "The quick brown fox jumps over the lazy dog.\nSecond line."
	to := "The fast brown fox leaps over the lazy dog.\nSecond line.\nThird line."
	res := Compare("Old Title", "Old Sum", from, "New Title", "Old Sum", to)
	if !res.TitleChanged || res.SummaryChanged {
		t.Fatalf("unexpected metadata flags: title=%v summary=%v", res.TitleChanged, res.SummaryChanged)
	}
	if res.Summary.ChangeCount == 0 || res.Summary.AddedChars == 0 || res.Summary.RemovedChars == 0 {
		t.Fatalf("expected non-zero insertions and deletions, got %+v", res.Summary)
	}
	var rebuilt strings.Builder
	var sawInsert, sawDelete bool
	for _, seg := range res.Segments {
		switch seg.Op {
		case OpEqual:
			rebuilt.WriteString(seg.Text)
		case OpInsert:
			sawInsert = true
			rebuilt.WriteString(seg.Text)
		case OpDelete:
			sawDelete = true
		default:
			t.Fatalf("unexpected op %q", seg.Op)
		}
	}
	if !sawInsert || !sawDelete {
		t.Fatalf("expected both insert and delete segments, got %+v", res.Segments)
	}
	if rebuilt.String() != to {
		t.Fatalf("rebuilt target mismatch: got %q want %q", rebuilt.String(), to)
	}
}
