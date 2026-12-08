package diff

import "testing"

func TestCompareSemanticDiffAndMetadataFlags(t *testing.T) {
	from := Snapshot{
		Title:        "AMV",
		Summary:      "Old summary",
		Aliases:      []string{"amv"},
		TagIDs:       []int64{10, 20},
		BodyMarkdown: "Line one.\nOriginal sentence.\nLine three.",
	}
	to := Snapshot{
		Title:        "AMV Guide",
		Summary:      "Old summary",
		Aliases:      []string{"amv", "mad"},
		TagIDs:       []int64{10, 20},
		BodyMarkdown: "Line one.\nUpdated sentence with detail.\nLine three.",
	}

	res := Compare(from, to)
	if !res.TitleChanged {
		t.Fatalf("expected TitleChanged=true")
	}
	if res.SummaryChanged {
		t.Fatalf("expected SummaryChanged=false")
	}
	if !res.AliasesChanged {
		t.Fatalf("expected AliasesChanged=true")
	}
	if res.TagsChanged {
		t.Fatalf("expected TagsChanged=false")
	}
	if res.Summary.AddedChars == 0 || res.Summary.RemovedChars == 0 || res.Summary.ChangeCount < 2 {
		t.Fatalf("expected real semantic diff changes, got %+v", res.Summary)
	}
	hasInsert, hasDelete := false, false
	for _, seg := range res.Segments {
		if seg.Op == OpInsert {
			hasInsert = true
		}
		if seg.Op == OpDelete {
			hasDelete = true
		}
	}
	if !hasInsert || !hasDelete {
		t.Fatalf("expected both insert and delete segments, got %+v", res.Segments)
	}
}
