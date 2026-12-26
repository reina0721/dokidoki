package shortcode_test

import (
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/articles/internal/shortcode"
)

func TestEncodeDecodeBijectionAndRefParsing(t *testing.T) {
	seen := make(map[string]int64, 512)
	samples := []int64{1, 2, 3, 42, 10042, 999999, (1 << 24) - 1, (1 << 24) + 7, (1 << 48) - 1}
	for i := int64(1); i <= 256; i++ {
		samples = append(samples, i)
	}
	for _, id := range samples {
		code, err := shortcode.Encode(id)
		if err != nil {
			t.Fatalf("Encode(%d): %v", id, err)
		}
		if len(code) != 12 || code[:3] != "DA1" {
			t.Fatalf("unexpected shortcode format %q for %d", code, id)
		}
		if prev, dup := seen[code]; dup && prev != id {
			t.Fatalf("collision between %d and %d on %q", prev, id, code)
		}
		seen[code] = id

		got, err := shortcode.Decode(code)
		if err != nil || got != id {
			t.Fatalf("Decode(%q) = %d, %v; want %d", code, got, err, id)
		}

		kind, _, parsedNo := shortcode.ParseRef(code)
		if kind != shortcode.RefArticleNo || parsedNo != id {
			t.Fatalf("ParseRef(%q) = (%v, %d), want RefArticleNo %d", code, kind, parsedNo, id)
		}
	}

	if _, err := shortcode.Encode(0); err == nil {
		t.Fatal("expected Encode(0) to fail")
	}
	if _, err := shortcode.Decode("DA1000000000"); err == nil {
		t.Fatal("expected non-Base58 character '0' to fail")
	}

	for _, tc := range []struct {
		raw    string
		wantK  shortcode.RefKind
		wantID string
		wantNo int64
	}{
		{raw: "10042", wantK: shortcode.RefArticleNo, wantNo: 10042},
		{raw: "cv10042", wantK: shortcode.RefArticleNo, wantNo: 10042},
		{raw: "CV10042", wantK: shortcode.RefArticleNo, wantNo: 10042},
		{raw: "01941234-5678-7abc-8def-0123456789ab", wantK: shortcode.RefArticleID, wantID: "01941234-5678-7abc-8def-0123456789ab"},
		{raw: "art-feed-1", wantK: shortcode.RefArticleID, wantID: "art-feed-1"},
		{raw: "DA1bad", wantK: shortcode.RefInvalidCode},
		{raw: "", wantK: shortcode.RefEmpty},
	} {
		k, id, no := shortcode.ParseRef(tc.raw)
		if k != tc.wantK || id != tc.wantID || no != tc.wantNo {
			t.Fatalf("ParseRef(%q) = (%v, %q, %d), want (%v, %q, %d)", tc.raw, k, id, no, tc.wantK, tc.wantID, tc.wantNo)
		}
	}
}
