package httpapi

import (
	"net/url"
	"testing"
)

type prefixOnly struct{ Cookies }

func (prefixOnly) DecimalPrefix(s string) (int64, bool) { return 12, s == "12junk" }

func TestContentPageSizeUsesNumericClampingAndDecimalPrefix(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int64
	}{
		{"", 100}, {"pageSize=", 1}, {"pageSize=-14", 1}, {"pageSize=17.9", 17}, {"pageSize=250", 100}, {"pageSize=12junk", 12}, {"pageSize=invalid", 100},
	} {
		v, err := url.ParseQuery(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := communityPageSize(v, prefixOnly{}); got != tc.want {
			t.Fatalf("%q: got %d, want %d", tc.raw, got, tc.want)
		}
	}
}
