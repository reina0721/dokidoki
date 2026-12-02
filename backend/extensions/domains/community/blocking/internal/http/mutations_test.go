package http

import (
	"net/url"
	"testing"
)

func TestBlockIDAndPageSizePreserveMissingValues(t *testing.T) {
	if blockID(nil) != nil {
		t.Fatal("missing ID became zero")
	}
	if got := blockID("3"); got == nil || *got != 0 {
		t.Fatalf("wrongly typed ID %v", got)
	}
	if got := blockID(3.125); got == nil || *got != 3.125 {
		t.Fatalf("fractional tag ID %v", got)
	}
	for _, tc := range []struct {
		q    url.Values
		want int64
	}{{nil, 100}, {url.Values{"pageSize": {""}}, 1}, {url.Values{"pageSize": {"0"}}, 1}, {url.Values{"pageSize": {"300"}}, 100}, {url.Values{"pageSize": {"2.9"}}, 2}} {
		if got := communityPageSize(tc.q, nil); got != tc.want {
			t.Errorf("query %v: %d", tc.q, got)
		}
	}
}
