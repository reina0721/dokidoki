package hashtag

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantDisp string
		wantNorm string
		wantOK   bool
	}{
		{"plain", "Summer Comiket", "Summer Comiket", "summer comiket", true},
		{"wrapped hash", "  #DokiDoki Live#  ", "DokiDoki Live", "dokidoki live", true},
		{"fullwidth NFKC", "＃Ａｎｉｍｅ　２０２６＃", "Anime 2026", "anime 2026", true},
		{"collapse internal spaces", "#  Spring   Festival  #", "Spring Festival", "spring festival", true},
		{"exact 50 runes", strings.Repeat("a", 50), strings.Repeat("a", 50), strings.Repeat("a", 50), true},
		{"51 runes rejected", strings.Repeat("a", 51), "", "", false},
		{"empty rejected", "  ##  ", "", "", false},
		{"inner hash rejected", "foo#bar", "", "", false},
		{"newline rejected", "line1\nline2", "", "", false},
		{"url rejected", "https://example.com", "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			disp, normKey, ok := NormalizeName(tc.raw)
			if ok != tc.wantOK || disp != tc.wantDisp || normKey != tc.wantNorm {
				t.Fatalf("NormalizeName(%q) = (%q, %q, %v), want (%q, %q, %v)",
					tc.raw, disp, normKey, ok, tc.wantDisp, tc.wantNorm, tc.wantOK)
			}
		})
	}
}

func TestExtractHashtagsDeduplicationLimitsAndEdgeCases(t *testing.T) {
	text := "Hello ＃ＤｏｋｉＤｏｋｉ＃ and #dokidoki# and #Anime 2026#!\n" +
		"Visit https://example.com/#section then ##DoubleWrapped##\n" +
		"#unclosed line\n#AfterNewline#"
	got := Extract(text)
	want := []ParsedTopic{
		{Name: "DokiDoki", NormalizedName: "dokidoki"},
		{Name: "Anime 2026", NormalizedName: "anime 2026"},
		{Name: "DoubleWrapped", NormalizedName: "doublewrapped"},
		{Name: "AfterNewline", NormalizedName: "afternewline"},
	}
	if len(got) != len(want) {
		t.Fatalf("Extract got %d items (%+v), want %d (%+v)", len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("item %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Verify max 10 topics per work cap.
	var sb strings.Builder
	for i := 1; i <= 15; i++ {
		fmt.Fprintf(&sb, "#Topic%02d# ", i)
	}
	capped := Extract(sb.String())
	if len(capped) != DefaultMaxTopicsLimit {
		t.Fatalf("expected %d topics max, got %d", DefaultMaxTopicsLimit, len(capped))
	}
	if capped[0].NormalizedName != "topic01" || capped[9].NormalizedName != "topic10" {
		t.Fatalf("unexpected capped order: first=%+v last=%+v", capped[0], capped[9])
	}

	// Verify oversized segment does not swallow following valid hashtag.
	longText := "#" + strings.Repeat("x", 55) + " #ValidTag#"
	afterLong := Extract(longText)
	if len(afterLong) != 1 || afterLong[0].NormalizedName != "validtag" {
		t.Fatalf("expected ValidTag after oversized segment, got %+v", afterLong)
	}
}

func TestNormalizeBatchMixedEntries(t *testing.T) {
	got := NormalizeBatch([]string{
		"PlainTopic",
		"#plaintopic#",
		"Post body with #Alpha# and ＃Ｂｅｔａ＃",
		"",
		strings.Repeat("z", 60),
	}, 10)
	if len(got) != 3 {
		t.Fatalf("expected 3 unique topics, got %+v", got)
	}
	if got[0].NormalizedName != "plaintopic" || got[1].NormalizedName != "alpha" || got[2].NormalizedName != "beta" {
		t.Fatalf("unexpected batch output: %+v", got)
	}
}
