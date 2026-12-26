package queryparser_test

import (
	"slices"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/search/internal/queryparser"
)

func TestParseAllStructuredOperators(t *testing.T) {
	q := `from:10086 "dokidoki live" -spoiler -"leak clip" #anime #音乐 concert mv`
	parsed := queryparser.Parse(q)

	if parsed.AuthorUID == nil || *parsed.AuthorUID != 10086 {
		t.Fatalf("AuthorUID = %v, want 10086", parsed.AuthorUID)
	}
	if !slices.Equal(parsed.ExactPhrases, []string{"dokidoki live"}) {
		t.Fatalf("ExactPhrases = %v", parsed.ExactPhrases)
	}
	if !slices.Equal(parsed.ExcludeTerms, []string{"spoiler", "leak clip"}) {
		t.Fatalf("ExcludeTerms = %v", parsed.ExcludeTerms)
	}
	if !slices.Equal(parsed.Topics, []string{"anime", "音乐"}) {
		t.Fatalf("Topics = %v", parsed.Topics)
	}
	if parsed.Keyword != "concert mv" {
		t.Fatalf("Keyword = %q, want %q", parsed.Keyword, "concert mv")
	}
	if parsed.DirectJump != nil {
		t.Fatalf("expected nil DirectJump for multi-operator query, got %+v", parsed.DirectJump)
	}
}

func TestParseDirectJumpNumericAndDK1ShortCode(t *testing.T) {
	cases := []struct {
		raw      string
		wantKind string
		wantRef  string
		wantNum  int64
		wantKw   string
	}{
		{"10086", queryparser.DirectJumpVideoID, "10086", 10086, "10086"},
		{"  42  ", queryparser.DirectJumpVideoID, "42", 42, "42"},
		{"DK1AbCdEf123", queryparser.DirectJumpShortCode, "DK1AbCdEf123", 0, "DK1AbCdEf123"},
		{"  DK19zXy78WqA  ", queryparser.DirectJumpShortCode, "DK19zXy78WqA", 0, "DK19zXy78WqA"},
		{"cv10042", queryparser.DirectJumpArticleNo, "cv10042", 10042, "cv10042"},
		{"  CV88  ", queryparser.DirectJumpArticleNo, "cv88", 88, "CV88"},
		{"DA1AbCdEf123", queryparser.DirectJumpArticleShortCode, "DA1AbCdEf123", 0, "DA1AbCdEf123"},
	}
	for _, tc := range cases {
		parsed := queryparser.Parse(tc.raw)
		if parsed.DirectJump == nil {
			t.Fatalf("%q: expected DirectJump, got nil", tc.raw)
		}
		if parsed.DirectJump.Kind != tc.wantKind || parsed.DirectJump.Ref != tc.wantRef || parsed.DirectJump.NumericID != tc.wantNum {
			t.Fatalf("%q: got %+v, want kind=%s ref=%s num=%d", tc.raw, parsed.DirectJump, tc.wantKind, tc.wantRef, tc.wantNum)
		}
		if parsed.Keyword != tc.wantKw {
			t.Fatalf("%q: Keyword = %q, want %q so normal hits still execute", tc.raw, parsed.Keyword, tc.wantKw)
		}
	}

	for _, nonJump := range []string{"", "0", "-10086", "cv0", "DK1short", "DA1short", "DK2AbCdEf123", "DA2AbCdEf123", "DK1AbCdEf1234", "10086 live"} {
		if parsed := queryparser.Parse(nonJump); parsed.DirectJump != nil {
			t.Fatalf("%q: unexpected DirectJump %+v", nonJump, parsed.DirectJump)
		}
	}
}

func TestParseEscapedQuotesAndMalformedOperators(t *testing.T) {
	parsed := queryparser.Parse(`from:abc - # "say \"hi\"" #tag#`)
	if parsed.AuthorUID != nil {
		t.Fatalf("invalid from:abc should not parse AuthorUID: %v", *parsed.AuthorUID)
	}
	if !slices.Equal(parsed.ExactPhrases, []string{`say "hi"`}) {
		t.Fatalf("ExactPhrases = %v", parsed.ExactPhrases)
	}
	if !slices.Equal(parsed.Topics, []string{"tag"}) {
		t.Fatalf("Topics = %v", parsed.Topics)
	}
	if len(parsed.ExcludeTerms) != 0 {
		t.Fatalf("lone '-' should not produce exclude term: %v", parsed.ExcludeTerms)
	}
}
