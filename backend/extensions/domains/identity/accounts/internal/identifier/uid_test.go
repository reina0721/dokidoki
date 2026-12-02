package identifier

import (
	"math"
	"reflect"
	"testing"
)

func TestPositiveIntegralJSONUID(t *testing.T) {
	for _, row := range []struct {
		value any
		ok    bool
	}{
		{float64(1), true}, {float32(1), true}, {float64(1<<53 - 1), true}, {float64(1 << 53), false}, {0.0, false}, {-1.0, false}, {0.5, false}, {math.NaN(), false}, {math.Inf(1), false}, {"1", false},
	} {
		if UID(reflect.ValueOf(row.value)) != row.ok {
			t.Errorf("unexpected UID classification for %v", row.value)
		}
	}
}
