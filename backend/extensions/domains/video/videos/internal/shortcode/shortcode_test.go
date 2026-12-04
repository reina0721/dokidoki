package shortcode

import "testing"

func TestShortCodeBijectionAndUniqueness(t *testing.T) {
	seen := map[string]int64{}
	samples := []int64{1, 2, 3, 42, 100, 99999, 1<<32 + 7, (1 << 48) - 1}
	for _, id := range samples {
		code, err := Encode(id)
		if err != nil {
			t.Fatalf("Encode(%d) failed: %v", id, err)
		}
		if prev, dup := seen[code]; dup {
			t.Fatalf("collision: %d and %d both encoded to %s", prev, id, code)
		}
		seen[code] = id
		back, err := Decode(code)
		if err != nil || back != id {
			t.Fatalf("Decode(%q) = (%d, %v), want %d", code, back, err, id)
		}
	}
	for _, bad := range []string{"", "DK1", "DK2111111111", "DK1000000000", "DK1OOOOOOOOO"} {
		if _, err := Decode(bad); err == nil {
			t.Fatalf("expected invalid shortcode %q to fail", bad)
		}
	}
}
