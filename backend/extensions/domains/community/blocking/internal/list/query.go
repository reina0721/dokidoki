package list

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Store interface {
	List(context.Context, string, BlockListQuery) ([]map[string]any, int64, error)
}
type Query struct {
	Store    Store
	Identity rules.Identity
}

type State uint8

const (
	MissingSession State = iota
	InvalidSession
	InvalidKind
	ReadFailed
	Listed
)

type Page struct {
	State State
	Count int64
	Rows  []map[string]any
	Err   error
}

func (b Query) List(ctx context.Context, uuid, token string, q BlockListQuery) Page {
	if uuid == "" || token == "" {
		return Page{State: MissingSession}
	}
	valid, err := b.Identity.ValidSession(ctx, rules.Subject{UUID: uuid}, token)
	if err != nil || !valid {
		return Page{State: InvalidSession, Err: err}
	}
	if _, ok := rules.Limit(q.Type); !ok {
		return Page{State: InvalidKind}
	}
	rows, count, err := b.Store.List(ctx, uuid, q)
	if err != nil {
		return Page{State: ReadFailed, Err: err}
	}
	return Page{State: Listed, Count: count, Rows: rows}
}
