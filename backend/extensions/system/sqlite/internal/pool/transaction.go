package pool

import (
	"context"
	"database/sql"
	"errors"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"modernc.org/sqlite"
	lib "modernc.org/sqlite/lib"
)

type sqlTxKey struct{}

func (p *Pool) View(ctx context.Context) (transaction.View, error) { return p.owner.View(ctx) }

func (p *Pool) RequireJoined(ctx context.Context) error {
	view, err := p.View(ctx)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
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

func (p *Pool) Within(ctx context.Context, fn func(context.Context) error) error {
	if fn == nil {
		return errors.New("missing SQLite transaction callback")
	}
	view, err := p.View(ctx)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if view == transaction.Active {
		return fn(ctx)
	}
	db := p.ready.Load()
	if db == nil {
		return errUnavailable
	}
	// Stop also rolls back an in-flight transaction whose caller outlives the host.
	ctx, cancel := context.WithCancel(ctx)
	unregister := context.AfterFunc(db.lifetime, cancel)
	defer func() { unregister(); cancel() }()
	if db.lifetime.Err() != nil {
		return errUnavailable
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: p.settings.Mode == "reader"})
	if err != nil {
		return storageError(err)
	}
	defer tx.Rollback()
	err = p.invoke(ctx, tx, fn)
	if err != nil {
		return storageError(err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return commitError(tx.Commit())
}

func (p *Pool) invoke(ctx context.Context, tx *sql.Tx, fn func(context.Context) error) error {
	ctx, end, err := p.owner.Enter(context.WithValue(ctx, sqlTxKey{}, tx), transaction.Active)
	if err != nil {
		return err
	}
	defer end()
	return fn(ctx)
}

func storageError(err error) error {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return err
	}
	switch sqliteErr.Code() {
	case lib.SQLITE_CONSTRAINT_PRIMARYKEY, lib.SQLITE_CONSTRAINT_UNIQUE:
		return errors.Join(transaction.ErrUnique, err)
	}
	switch sqliteErr.Code() & 255 {
	case lib.SQLITE_BUSY, lib.SQLITE_LOCKED:
		return errors.Join(transaction.ErrConflict, err)
	}
	return err
}

// database/sql returns the canceled begin context without dispatching COMMIT.
// If an actual commit cannot be acknowledged, a later cancellation is not
// sufficient evidence of rollback.
func commitError(err error) error {
	if err == nil {
		return nil
	}
	var e *sqlite.Error
	if errors.As(err, &e) {
		switch e.Code() & 255 {
		case lib.SQLITE_BUSY, lib.SQLITE_LOCKED, lib.SQLITE_CONSTRAINT:
			return storageError(err)
		}
	}
	if err == context.Canceled || err == context.DeadlineExceeded || err == sql.ErrTxDone {
		return err
	}
	return errors.Join(transaction.ErrCommitUnknown, err)
}
