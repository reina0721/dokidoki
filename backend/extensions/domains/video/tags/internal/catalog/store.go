package catalog

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/video/tags/api"
)

// Store reads the current catalog and assigns IDs to newly registered tags.
type Store interface {
	Create(context.Context, []api.TagLanguage) (int64, error)
	Search(context.Context, string) ([]api.TagSnapshot, error)
	ByIDs(context.Context, []float64) ([]api.TagSnapshot, error)
}

type Pattern interface{ Classify(string) (bool, bool) }
type Catalog struct {
	Store    Store
	Patterns Pattern
}
type State uint8

const (
	InvalidInput State = iota
	InvalidPattern
	StoreFailed
	Completed
)

type Creation struct {
	State State
	ID    int64
	Err   error
}

func (c Catalog) Create(ctx context.Context, names []api.TagLanguage) Creation {
	if len(names) == 0 {
		return Creation{State: InvalidInput}
	}
	id, err := c.Store.Create(ctx, names)
	if err != nil {
		return Creation{State: StoreFailed, Err: err}
	}
	return Creation{State: Completed, ID: id}
}

type Selection struct {
	State State
	Tags  []api.TagSnapshot
	Err   error
}

func selected(rows []api.TagSnapshot, err error) Selection {
	if err != nil {
		return Selection{State: StoreFailed, Err: err}
	}
	return Selection{State: Completed, Tags: rows}
}
func (c Catalog) Search(ctx context.Context, pattern string) Selection {
	if pattern == "" {
		return Selection{State: InvalidInput}
	}
	if valid, _ := c.Patterns.Classify(pattern); !valid {
		return Selection{State: InvalidPattern}
	}
	return selected(c.Store.Search(ctx, pattern))
}
func (c Catalog) ByIDs(ctx context.Context, ids []float64) Selection {
	if len(ids) == 0 {
		return Selection{State: InvalidInput}
	}
	return selected(c.Store.ByIDs(ctx, ids))
}
