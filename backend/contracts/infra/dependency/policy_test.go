package dependency

import "testing"

type canonicalLookup struct{ keys []string }

func (s *canonicalLookup) Lookup(k string) (string, bool) {
	s.keys = append(s.keys, k)
	return "", false
}
func TestCanonicalPolicyNeedsNoLegacyConfiguration(t *testing.T) {
	s := new(canonicalLookup)
	if _, err := LoadPolicy(s, "VIDEO_INDEX_DEPENDENCY_POLICY", ""); err != nil {
		t.Fatal(err)
	}
	if len(s.keys) != 1 || s.keys[0] != "VIDEO_INDEX_DEPENDENCY_POLICY" {
		t.Fatal(s.keys)
	}
}
