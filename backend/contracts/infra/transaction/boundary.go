// Package transaction marks the unit of work shared by participating repositories.
package transaction

import (
	"context"
	"errors"
	"sync/atomic"
)

// View describes whether a read may use a shared cache.
type View uint8

const (
	Public View = iota
	Private
	Active
)

type Boundary interface {
	RequireJoined(context.Context) error
	OwnCommit(context.Context, func(context.Context) error) error
	View(context.Context) (View, error)
}

var (
	ErrForeignOwner  = errors.New("transaction belongs to a different storage owner")
	ErrScopeEnded    = errors.New("transaction scope has ended")
	ErrNotJoined     = errors.New("an active transaction is required")
	ErrAlreadyJoined = errors.New("an independent commit is required")
	ErrCommitUnknown = errors.New("transaction commit was not confirmed")
	ErrUnique        = errors.New("unique constraint violation")
	ErrNotFound      = errors.New("storage record not found")
	ErrConflict      = errors.New("storage conflict")
)

// Owner identifies one host instance independently of its driver. It contains
// no connection or session. Keep one address for the lifetime of the host.
type Owner struct{ identity byte }

type scopeKey struct{}
type scope struct {
	owner  *Owner
	view   View
	parent *scope
	ended  atomic.Bool
}

func (o *Owner) View(ctx context.Context) (View, error) {
	s, _ := ctx.Value(scopeKey{}).(*scope)
	if s == nil {
		return Public, nil
	}
	for cursor := s; cursor != nil; cursor = cursor.parent {
		if cursor.owner != o {
			return Public, ErrForeignOwner
		}
		if cursor.ended.Load() {
			return Public, ErrScopeEnded
		}
	}
	return s.view, nil
}

// Enter binds a driver's callback to an owner. The caller ends the scope as
// soon as the callback returns, including on panic or a driver retry.
func (o *Owner) Enter(ctx context.Context, v View) (context.Context, func(), error) {
	current, err := o.View(ctx)
	if err != nil {
		return nil, nil, err
	}
	if v != Active && v != Private {
		return nil, nil, errors.New("invalid storage transaction view")
	}
	if current == Active {
		return nil, nil, ErrAlreadyJoined
	}
	parent, _ := ctx.Value(scopeKey{}).(*scope)
	s := &scope{owner: o, view: v, parent: parent}
	return context.WithValue(ctx, scopeKey{}, s), func() { s.ended.Store(true) }, nil
}
