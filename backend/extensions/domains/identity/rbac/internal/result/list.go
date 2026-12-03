package result

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/rbac/internal/store"
	"math"
)

type PageState uint8

const (
	InvalidPage PageState = iota
	ListFailed
	Empty
	Found
)

type Page[T any] struct {
	State PageState
	Rows  []T
	Count int64
	Cause error
}

func Search[T any](ctx context.Context, q store.RBACSearch, fetch func(context.Context, store.RBACSearch) ([]T, int64, error)) Page[T] {
	if q.Page < 1 || q.PageSize < 1 || q.PageSize > 100 || q.Page-1 > math.MaxInt64/q.PageSize {
		return Page[T]{State: InvalidPage}
	}
	rows, n, err := fetch(ctx, q)
	if err != nil {
		return Page[T]{State: ListFailed, Cause: err}
	}
	if n == 0 {
		return Page[T]{State: Empty}
	}
	return Page[T]{State: Found, Rows: rows, Count: n}
}
