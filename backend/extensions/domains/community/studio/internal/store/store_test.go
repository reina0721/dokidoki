package store

import (
	"slices"
	"testing"
)

func TestStorePureHelpers(t *testing.T) {
	// Minute truncation floors seconds/millis cleanly.
	if got := TruncateToMinute(1700000099999); got != 1700000040000 {
		t.Fatalf("TruncateToMinute = %d, want 1700000040000", got)
	}
	if got := TruncateToMinute(0); got != 0 {
		t.Fatalf("TruncateToMinute(0) = %d, want 0", got)
	}

	// Blocked words deduplication & case-insensitive matching.
	norm := NormalizeBlockedWords([]string{"  spam  ", "SPAM", "", "spoiler", "Spoiler"})
	if !slices.Equal(norm, []string{"spam", "spoiler"}) {
		t.Fatalf("NormalizeBlockedWords = %v, want [spam spoiler]", norm)
	}
	if !TextMatchesBlockedWords("Watch out for a huge SPOILER here!", norm) {
		t.Fatal("expected blocked word match")
	}
	if TextMatchesBlockedWords("Great video, thank you!", norm) {
		t.Fatal("unexpected blocked word match on clean text")
	}

	// Retention bucket quantization, traffic sources, devices, and tag key sanitization.
	if got := normalizeRetentionBucket(47); got != 40 {
		t.Fatalf("normalizeRetentionBucket(47) = %d, want 40", got)
	}
	if got := normalizeRetentionBucket(120); got != 100 {
		t.Fatalf("normalizeRetentionBucket(120) = %d, want 100", got)
	}
	if got := normalizeTrafficSource("Search"); got != "search" {
		t.Fatalf("normalizeTrafficSource = %q, want search", got)
	}
	if got := normalizeTrafficSource("unknown"); got != "" {
		t.Fatalf("expected empty traffic source, got %q", got)
	}
	if got := normalizeDevice("iOS"); got != "ios" {
		t.Fatalf("normalizeDevice = %q, want ios", got)
	}
	if got := sanitizeTagKey("go.1.27$beta"); got != "go_1_27_beta" {
		t.Fatalf("sanitizeTagKey = %q", got)
	}
}
