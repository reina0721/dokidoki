package subject

import "testing"

func TestDecimalUIDPrefix(t *testing.T) {
	for _, x := range []struct {
		raw string
		n   int64
		ok  bool
	}{{"  +0suffix", 0, true}, {"-12.2", -12, true}, {"uid=3", 0, false}, {"99999999999999999999", 9223372036854775807, false}} {
		n, ok := DecimalPrefix(x.raw)
		if n != x.n || ok != x.ok {
			t.Errorf("%q = %d,%v", x.raw, n, ok)
		}
	}
}
