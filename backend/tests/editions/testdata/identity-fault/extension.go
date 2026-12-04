// Package identityfault is installed only in the disposable fault edition.
// The transaction and every enlisted domain write belong to the real host.
package identityfault

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

type lostAcknowledgement struct{ source transaction.Transactor }

func (l lostAcknowledgement) Within(ctx context.Context, f func(context.Context) error) error {
	if err := l.source.Within(ctx, f); err != nil {
		return err
	}
	return transaction.ErrCommitUnknown
}
func Bind(source transaction.Transactor) (result transaction.Transactor, err error) {
	return lostAcknowledgement{source: source}, nil
}
