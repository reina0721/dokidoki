package ballot

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/votes/api"
)

type Owner struct {
	Video, UID int64
	UUID       string
}
type Facts interface {
	Active(context.Context, Owner, bool) (bool, error)
	Deactivate(context.Context, Owner, bool, int64) (int64, error)
	// Activate claims the canonical stored row and retires any duplicate active
	// rows. It reports if the claimed row already held a vote with no new time.
	Activate(context.Context, Owner, bool, int64) (bool, error)
	Count(context.Context, int64, bool) (int64, error)
}
type Ledger struct {
	Facts Facts
	Tx    transaction.Transactor
	Locks SessionLock
	Clock clock.Source
}

func (v Ledger) ChangeVideoVote(ctx context.Context, video int64, uuid, token string, down, cancel bool) (int64, error) {
	var count int64
	var duplicate bool
	err := v.Tx.Within(ctx, func(tx context.Context) error {
		duplicate = false
		uid, restore, err := v.lockAccount(tx, uuid, token)
		if err != nil {
			return err
		}
		now := clock.Now(v.Clock).UnixMilli()
		owner := Owner{Video: video, UID: uid, UUID: uuid}
		if cancel {
			n, err := v.Facts.Deactivate(tx, owner, down, now)
			if err != nil {
				return err
			}
			if n == 0 {
				return api.ErrAbsent
			}
		} else {
			active, err := v.Facts.Active(tx, owner, down)
			if err != nil {
				return err
			}
			if _, err = v.Facts.Deactivate(tx, owner, !down, now); err != nil {
				return err
			}
			prior, err := v.Facts.Activate(tx, owner, down, now)
			if err != nil {
				return err
			}
			duplicate = prior || active
		}
		count, err = v.Facts.Count(tx, video, down)
		if err != nil {
			return err
		}
		return restore()
	})
	if err == nil && duplicate {
		return count, api.ErrExists
	}
	return count, err
}
