package http

import (
	"math"
	"testing"
)

func TestFollowUIDAcceptsExactNumbersOnly(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  int64
		ok    bool
	}{{float64(9007199254740991), 9007199254740991, true}, {float64(9007199254740992), 0, false}, {float64(-4), -4, true}, {1.1, 0, false}, {math.NaN(), 0, false}, {"123", 0, false}, {nil, 0, false}, {int32(25), 25, true}} {
		n, ok := followUID(tc.input)
		if n != tc.want || ok != tc.ok {
			t.Errorf("uid(%v)=%d,%t", tc.input, n, ok)
		}
	}
}
