package section

import (
	"maps"
	"testing"
)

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

func TestSuffixSelectsOneUnambiguousValueOnlyWhenRequested(t *testing.T) {
	values := map[string]string{"OTHER": "private", "A_OLD_FIELD": "first", "B_OLD_FIELD": "", "A_OLD_FIELD_TRAILING": "unrelated"}
	if got := Select(values, []string{"EMPTY_OWNER"}); len(got) != 0 {
		t.Fatal("unselected suffix contributed a value")
	}
	keys := []string{"*_OLD_FIELD"}
	want := map[string]string{"*_OLD_FIELD": "first"}
	if got := Select(values, keys); !maps.Equal(got, want) {
		t.Fatal("empty matches and unrelated keys must not affect a selected suffix")
	}
	values["B_OLD_FIELD"] = "first"
	if got := Select(values, keys); !maps.Equal(got, want) {
		t.Fatal("identical matches must resolve to one private value")
	}
	values["B_OLD_FIELD"] = "conflict"
	if got := Select(values, keys); len(got) != 0 {
		t.Fatal("conflicting values must leave the suffix unset")
	}
	if got := Select(values, []string{"*", "*_", "A_*"}); len(got) != 0 {
		t.Fatal("unsupported wildcard syntax exposed input")
	}
}

func TestNewMailKeySeesOnlyPresenceOfConflictingLegacySenders(t *testing.T) {
	const wildcard = "*_EMAIL_SENDER_ADDRESS"
	const current = "MAIL_FROM_ADDRESS"
	src := map[string]string{"A_EMAIL_SENDER_ADDRESS": "one", "B_EMAIL_SENDER_ADDRESS": "two", current: "three"}
	if _, ok := Select(src, []string{wildcard})[wildcard]; ok {
		t.Fatal("pure legacy ambiguity must remain absent")
	}
	m := Select(src, []string{current, wildcard})
	v, ok := m[wildcard]
	if !ok || v != "" || len(m) != 2 {
		t.Fatal("missing conflict marker or leaked value")
	}
	delete(src, current)
	if m = Select(src, []string{current, wildcard}); len(m) != 0 {
		t.Fatal("absence of the new key changed historical selection")
	}
}
