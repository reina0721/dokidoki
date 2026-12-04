package pool

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/system/mongo/internal/session"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (p *Pool) View(ctx context.Context) (transaction.View, error) {
	view, err := p.owner.View(ctx)
	if err != nil {
		return transaction.Public, err
	}
	db := p.Database()
	if db == nil {
		return transaction.Public, session.ErrUnavailable
	}
	s := mongo.SessionFromContext(ctx)
	if s == nil {
		if view == transaction.Active {
			return transaction.Public, transaction.ErrNotJoined
		}
		return view, nil
	}
	if s.Client() != db.Client() {
		return transaction.Public, errors.Join(transaction.ErrForeignOwner, mongo.ErrWrongClient)
	}
	if s.TransactionRunning() {
		return transaction.Active, nil
	}
	if view == transaction.Active {
		return transaction.Public, transaction.ErrScopeEnded
	}
	return transaction.Private, nil
}

func (p *Pool) RequireJoined(ctx context.Context) error {
	view, err := p.View(ctx)
	if err != nil {
		return err
	}
	if view != transaction.Active {
		return transaction.ErrNotJoined
	}
	return nil
}

func (p *Pool) OwnCommit(ctx context.Context, fn func(context.Context) error) error {
	view, err := p.View(ctx)
	if err != nil {
		return err
	}
	if view == transaction.Active {
		return transaction.ErrAlreadyJoined
	}
	return p.Within(ctx, fn)
}
