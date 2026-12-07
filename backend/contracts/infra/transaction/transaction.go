// Package transaction declares the synchronous single-owner transaction capability
// and context ownership markers used to enforce cross-extension transaction isolation.
package transaction

import (
	"context"
	"errors"
)

// ErrCommitUnconfirmed means the owner could not establish the final commit outcome.
var ErrCommitUnconfirmed = errors.New("transaction commit unconfirmed")

// ErrCrossOwnerTransaction is returned when an extension attempts to join or require
// a database transaction started by a different extension owner.
var ErrCrossOwnerTransaction = errors.New("cross-owner database transaction sharing is forbidden")

// Transactor invokes the operation with the driver's transaction context.
// Repositories nested inside the operation must belong to the same extension owner
// and use that exact context.
type Transactor interface {
	Within(context.Context, func(context.Context) error) error
}

type txOwnerKey struct{}
type txHandleKey struct{}

type ownedHandle struct {
	owner  string
	handle any
}

// WithOwner stamps ctx with the owning extension manifest ID of the active transaction.
func WithOwner(ctx context.Context, owner string) context.Context {
	return context.WithValue(ctx, txOwnerKey{}, owner)
}

// OwnerFrom returns the active transaction's owning extension manifest ID, if any.
func OwnerFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	owner, _ := ctx.Value(txOwnerKey{}).(string)
	return owner
}

// DetachOwner strips transaction ownership and handle markers when crossing into
// an independent extension or out-of-band boundary.
func DetachOwner(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	ctx = context.WithValue(ctx, txOwnerKey{}, "")
	return context.WithValue(ctx, txHandleKey{}, ownedHandle{})
}

// WithHandle binds an opaque driver transaction handle strictly scoped to owner.
func WithHandle(ctx context.Context, owner string, handle any) context.Context {
	ctx = WithOwner(ctx, owner)
	return context.WithValue(ctx, txHandleKey{}, ownedHandle{owner: owner, handle: handle})
}

// HandleFrom retrieves the active driver handle only if it belongs to expectedOwner.
// If an active transaction belongs to a different owner, ErrCrossOwnerTransaction is returned.
func HandleFrom(ctx context.Context, expectedOwner string) (any, bool, error) {
	if ctx == nil {
		return nil, false, nil
	}
	cur, _ := ctx.Value(txHandleKey{}).(ownedHandle)
	if cur.handle == nil {
		if activeOwner := OwnerFrom(ctx); activeOwner != "" && expectedOwner != "" && activeOwner != expectedOwner {
			return nil, false, ErrCrossOwnerTransaction
		}
		return nil, false, nil
	}
	if expectedOwner != "" && cur.owner != "" && cur.owner != expectedOwner {
		return nil, false, ErrCrossOwnerTransaction
	}
	return cur.handle, true, nil
}
