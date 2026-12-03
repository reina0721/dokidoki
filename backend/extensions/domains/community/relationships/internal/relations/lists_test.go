package relations

import (
	"testing"
)

func TestInvalidPageAndTargetFailBeforeStorage(t *testing.T) {
	f := new(Feed)
	if r := f.Stats(t.Context(), 0); r.State != InvalidPage {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		uid, page, size int64
		fans            bool
	}{{1, 0, 100, false}, {1, 1, 0, true}, {-1, 1, 1, false}} {
		r := f.List(t.Context(), "", "", tc.uid, tc.page, tc.size, tc.fans)
		if r.State != InvalidPage || r.Fans != tc.fans || r.Rows != nil {
			t.Fatal(r)
		}
	}
}
