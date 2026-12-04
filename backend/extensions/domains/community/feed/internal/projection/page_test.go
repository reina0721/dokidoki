package projection

import (
	"math"
	"testing"
)

func TestOffsetRejectsInvalidOrOverflowingWindow(t *testing.T) {
	for _, q := range [][2]int64{{0, 1}, {1, 0}, {math.MaxInt64, 2}} {
		if _, err := offset(q[0], q[1]); err == nil {
			t.Fatal(q)
		}
	}
}
