package mutation

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type Store interface {
	Write(context.Context, string, string, rules.BlockMutation) error
}
type Actions struct {
	Store    Store
	Patterns rules.Pattern
}

type State uint8

const (
	InvalidKind State = iota
	InvalidTarget
	UnsafePattern
	UserMissing
	Self
	InvalidSession
	Quota
	Exists
	Absent
	WriteFailed
	Applied
)

type Change struct {
	Kind   rules.BlockKind
	Remove bool
	State  State
	Err    error
}

func (s Actions) Write(ctx context.Context, uuid, token string, kind rules.BlockKind, remove bool, input rules.BlockWriteInput) Change {
	out := Change{Kind: kind, Remove: remove}
	limit, ok := rules.Limit(kind)
	if !ok {
		out.State = InvalidKind
		return out
	}
	m := rules.BlockMutation{Kind: kind, Remove: remove, MaxBeforeInsert: limit}
	valid, safe := rules.Target(s.Patterns, &m, input)
	if !valid {
		out.State = InvalidTarget
		return out
	}
	if !safe {
		out.State = UnsafePattern
		return out
	}
	err := s.Store.Write(ctx, uuid, token, m)
	switch {
	case err == nil:
		out.State = Applied
	case fault.Is(err, rules.ErrBlockUserMissing):
		out.State = UserMissing
	case fault.Is(err, rules.ErrBlockSelf):
		out.State = Self
	case fault.Is(err, rules.ErrBlockSession):
		out.State = InvalidSession
	case fault.Is(err, rules.ErrBlockQuota):
		out.State = Quota
	case fault.Is(err, rules.ErrBlockExists):
		out.State = Exists
	case fault.Is(err, rules.ErrBlockMissing):
		out.State = Absent
	default:
		out.State, out.Err = WriteFailed, err
	}
	return out
}
