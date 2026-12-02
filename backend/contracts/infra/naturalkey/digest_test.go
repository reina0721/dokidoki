package naturalkey

import (
	"encoding/hex"
	"slices"
	"testing"
)

func TestLegacyOrderedJSONDigests(t *testing.T) {
	for _, tc := range []struct {
		parts []string
		want  string
	}{
		{nil, "74234e98afe7498fb5daf1f3"},
		{[]string{}, "4f53cda18c2baa0c0354bb5f"},
		{[]string{"viewer", "3", "video", "10"}, "9ea6a2b64768396dde7cfcda"},
		{[]string{"viewer", "3", "10", "1781481600000"}, "8758166f312faca6efb6e5fd"},
		{[]string{"feed-group", "legacy<&>\n"}, "698581d307631d6e58d661cf"},
		{[]string{"ab", "c"}, "825825018f58e795ae2d3d8d"},
		{[]string{"a", "bc"}, "42a6f3f44be0aaf23c936b15"},
	} {
		b := Digest12(tc.parts...)
		if got := hex.EncodeToString(b[:]); got != tc.want {
			t.Fatalf("historical BSON prefix = %s, want %s", got, tc.want)
		}
	}
}

type suppliedKey struct {
	calls int
	parts []string
}

func (k *suppliedKey) StableDocumentID(parts ...string) [12]byte {
	k.calls++
	k.parts = slices.Clone(parts)
	return [12]byte{42}
}
func TestResolveUsesSelectedProviderOnceAndSupportsNil(t *testing.T) {
	parts := []string{"domain", "sample"}
	selected := new(suppliedKey)
	if key := Resolve(selected, parts...); key != ([12]byte{42}) || selected.calls != 1 || !slices.Equal(selected.parts, parts) {
		t.Fatal("selected provider lost key inputs")
	}
	if Resolve[[12]byte](nil, parts...) != Digest12(parts...) {
		t.Fatal("nil source changed the historical key")
	}
}
