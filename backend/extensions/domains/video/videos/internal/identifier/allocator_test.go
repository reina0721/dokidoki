package identifier

import "testing"

func TestVideoJumpTableZeroHardcodedSkipsAndAtomicReplace(t *testing.T) {
	jt := NewJumpTable()
	for _, id := range []int64{1, 4, 42, 404, 1000} {
		if got := jt.NextEligible(id); got != id {
			t.Fatalf("default jump table must have zero hardcoded skips: got %d for %d", got, id)
		}
	}
	jt.Replace([]Interval{{Start: 10, End: 20}, {Start: 21, End: 25}, {Start: 100, End: 100}})
	if got := jt.NextEligible(15); got != 26 {
		t.Fatalf("expected jump to 26, got %d", got)
	}
	if got := jt.NextEligible(100); got != 101 {
		t.Fatalf("expected jump to 101, got %d", got)
	}
	if got := jt.NextEligible(99); got != 99 {
		t.Fatalf("expected 99 unchanged, got %d", got)
	}
}
