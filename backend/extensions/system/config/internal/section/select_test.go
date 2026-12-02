package section

import "testing"

func TestSelectOmitsForeignAndMissingFields(t *testing.T) {
	src := map[string]string{"A": "", "OTHER": "private"}
	out := Select(src, []string{"A", "ABSENT"})
	if len(out) != 1 {
		t.Fatal("section leaked undeclared or absent key")
	}
	if v, ok := out["A"]; !ok || v != "" {
		t.Fatal("missing explicit empty value")
	}
	out["A"] = "changed"
	if src["A"] != "" {
		t.Fatal("section mutated source")
	}
}
