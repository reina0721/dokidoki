package result

import (
	"context"
	"testing"

	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/api"
)

func TestSearchDistinguishesInvalidAndEmptyPage(t *testing.T) {
	calls := 0
	fetch := func(context.Context, api.RBACSearch) ([]int, int64, error) { calls++; return []int{}, 0, nil }
	if Search(t.Context(), api.RBACSearch{}, fetch).State != InvalidPage || calls != 0 {
		t.Fatal("invalid page accessed storage")
	}
	if Search(t.Context(), api.RBACSearch{Page: 1, PageSize: 1}, fetch).State != Empty || calls != 1 {
		t.Fatal("empty collection lost")
	}
}
