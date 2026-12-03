package tags

import (
	"testing"
	"time"
)

type searchConfig map[string]string

func (v searchConfig) Lookup(k string) (string, bool) { s, ok := v[k]; return s, ok }
func TestSearchBudgetRequiresPositiveDurationAndOmitsInputFromErrors(t *testing.T) {
	const key = "TAG_SEARCH_QUERY_TIMEOUT"
	for raw, want := range map[string]time.Duration{"": 0, "250ms": 250 * time.Millisecond} {
		cfg, err := LoadSearch(t.Context(), searchConfig{key: raw})
		if err != nil || cfg.Timeout != want {
			t.Fatal(cfg, err)
		}
	}
	for _, raw := range []string{"0s", "-1ns", "input-sentinel", "9000000000000000000h"} {
		if _, err := LoadSearch(t.Context(), searchConfig{key: raw}); err == nil || err.Error() != "invalid configuration field "+key {
			t.Fatal("unexpected diagnostic")
		}
	}
}
