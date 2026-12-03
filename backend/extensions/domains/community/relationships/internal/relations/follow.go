package relations

import "context"

type Changes interface {
	Target(context.Context, int64) (string, error)
	Change(context.Context, string, string, int64, bool) error
}
type Pages interface {
	Target(context.Context, int64) (string, error)
	Stats(context.Context, string) (int64, int64, error)
	List(context.Context, string, string, string, bool, int64, int64) (int64, []Row, error)
}
type Mutations struct{ Store Changes }
type Feed struct{ Store Pages }

func (s *Mutations) Target(ctx context.Context, uid int64) (string, error) {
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

func (s *Mutations) Follow(ctx context.Context, uuid, token string, uid int64, remove bool) Change {
	if uid <= 0 {
		return Change{State: InvalidTarget, Remove: remove}
	}
	err := s.Store.Change(ctx, uuid, token, uid, remove)
	state := ChangeFailed
	switch {
	case err == nil:
		state = Changed
	case failed(err, ErrFollowSelf):
		state = Self
	case failed(err, ErrOriginDenied):
		state = OriginRejected
	case failed(err, ErrInvalidSession):
		state = SessionRejected
	case failed(err, ErrFollowTarget):
		state = TargetAbsent
	case failed(err, ErrFollowExists):
		state = AlreadyFollowing
	case failed(err, ErrFollowMissing):
		state = NotFollowing
	case failed(err, ErrFollowArchive):
		state = ArchiveFailed
	}
	return Change{State: state, Remove: remove, Err: err}
}
