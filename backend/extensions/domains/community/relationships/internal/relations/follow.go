package relations

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

type Store interface {
	Target(context.Context, int64) (string, error)
	Change(context.Context, string, string, int64, bool) error
	Stats(context.Context, string) (int64, int64, error)
	List(context.Context, string, string, string, bool, int64, int64) (int64, []map[string]any, error)
}
type Feed struct{ Store Store }

func (s *Feed) Target(ctx context.Context, uid int64) (string, error) {
	return s.Store.Target(ctx, uid)
}

type ChangeState uint8

const (
	InvalidTarget ChangeState = iota
	Changed
	Self
	OriginRejected
	SessionRejected
	TargetAbsent
	AlreadyFollowing
	NotFollowing
	ArchiveFailed
	ChangeFailed
)

type Change struct {
	State  ChangeState
	Remove bool
	Err    error
}

func (s *Feed) Follow(ctx context.Context, uuid, token string, uid int64, remove bool) Change {
	if uid <= 0 {
		return Change{State: InvalidTarget, Remove: remove}
	}
	err := s.Store.Change(ctx, uuid, token, uid, remove)
	state := ChangeFailed
	switch {
	case err == nil:
		state = Changed
	case errors.Is(err, store.ErrFollowSelf):
		state = Self
	case errors.Is(err, store.ErrOriginDenied):
		state = OriginRejected
	case errors.Is(err, store.ErrInvalidSession):
		state = SessionRejected
	case errors.Is(err, store.ErrFollowTarget):
		state = TargetAbsent
	case errors.Is(err, store.ErrFollowExists):
		state = AlreadyFollowing
	case errors.Is(err, store.ErrFollowMissing):
		state = NotFollowing
	case errors.Is(err, store.ErrFollowArchive):
		state = ArchiveFailed
	}
	return Change{State: state, Remove: remove, Err: err}
}
