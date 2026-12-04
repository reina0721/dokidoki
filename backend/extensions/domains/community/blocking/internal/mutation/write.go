package mutation

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Targets interface {
	TargetUUID(context.Context, float64) (string, error)
}
type Locks interface {
	LockSession(context.Context, string, string) (int64, func() error, error)
}
type RuleWrites interface {
	ReserveWrite(context.Context) error
	Change(context.Context, string, int64, rules.BlockMutation, string, int64) error
}
type Writer struct {
	Rules     RuleWrites
	Tx        transaction.Transactor
	Accounts  Targets
	Locks     Locks
	Clock     clock.Source
	Admission admission.Policy
}

func (s *Writer) Write(ctx context.Context, uuid, token string, m rules.BlockMutation) error {
	if uuid == "" {
		return rules.ErrBlockUserMissing
	}
	return s.Tx.Within(ctx, func(tx context.Context) error {
		if err := s.Rules.ReserveWrite(tx); err != nil {
			return err
		}
		value, err := s.resolveTarget(tx, uuid, m)
		if err != nil {
			return err
		}
		uid, restore, err := s.Locks.LockSession(tx, uuid, token)
		if err != nil {
			return rules.AccountLockError(err)
		}
		if !admission.AllowOrigin(tx, s.Admission, admission.Guarded) {
			// The session lock and its preimage belong to this same transaction.
			return rules.ErrBlockSession
		}
		if err = s.Rules.Change(tx, uuid, uid, m, value, clock.Now(s.Clock).UnixMilli()); err != nil {
			return err
		}
		return restore()
	})
}

// resolveTarget returns the UUID used in blocklists for both user actions.
func (s *Writer) resolveTarget(ctx context.Context, owner string, m rules.BlockMutation) (string, error) {
	if m.Kind != rules.BlockUser && m.Kind != rules.BlockHide {
		return m.Value, nil
	}
	if m.TargetUID <= 0 {
		return "", rules.ErrBlockUserMissing
	}
	target, err := s.Accounts.TargetUUID(ctx, m.TargetUID)
	if fault.Is(err, transaction.ErrNotFound) || (err == nil && target == "") {
		return "", rules.ErrBlockUserMissing
	}
	if err == nil && target == owner {
		return "", rules.ErrBlockSelf
	}
	return target, err
}
