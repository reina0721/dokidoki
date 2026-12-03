package result

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"testing"
)

func TestSearchDistinguishesInvalidAndEmptyPage(t *testing.T) {
	calls := 0
	fetch := func(context.Context, store.RBACSearch) ([]int, int64, error) { calls++; return []int{}, 0, nil }
	if Search(t.Context(), store.RBACSearch{}, fetch).State != InvalidPage || calls != 0 {
		t.Fatal("invalid page accessed storage")
	}
	if Search(t.Context(), store.RBACSearch{Page: 1, PageSize: 1}, fetch).State != Empty || calls != 1 {
		t.Fatal("empty collection lost")
	}
}
