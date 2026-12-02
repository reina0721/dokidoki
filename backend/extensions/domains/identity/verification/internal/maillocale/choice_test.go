package maillocale

import "testing"

func TestExplicitSelectionSurvivesNestedCallsAndZeroAcceptsDirectInput(t *testing.T) {
	var unset Choice
	if unset.Tag() != "zh-Hans-CN" || unset.Or("ii").Tag() != "en" {
		t.Fatal("zero choice lost direct fallback")
	}
	for _, raw := range []string{"", "EN-us", " fr_CA ", "ii", "zh-yue"} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()
			chosen := Select(raw)
			if next := chosen.Or("ja"); next != chosen {
				t.Fatal("request selection changed downstream")
			}
		})
	}
}
