package relations

import "context"

type ReadState uint8

const (
	InvalidPage ReadState = iota
	MissingTarget
	TargetLookupFailed
	ReadFailed
	Private
	Read
)

type Totals struct {
	State           ReadState
	Following, Fans int64
}

func (s *Feed) Stats(ctx context.Context, uid int64) Totals {
	if uid <= 0 {
		return Totals{State: InvalidPage}
	}
	target, err := s.Store.Target(ctx, uid)
	if failed(err, ErrFollowTarget) {
		return Totals{State: MissingTarget}
	}
	if err != nil {
		return Totals{State: TargetLookupFailed}
	}
	following, fans, err := s.Store.Stats(ctx, target)
	if err != nil {
		return Totals{State: ReadFailed}
	}
	return Totals{State: Read, Following: following, Fans: fans}
}

type Page struct {
	State ReadState
	Fans  bool
	Count int64
	Rows  []Row
}

func (s *Feed) List(ctx context.Context, viewer, token string, uid, page, size int64, fans bool) Page {
	result := Page{State: InvalidPage, Fans: fans}
	if uid <= 0 || page <= 0 || size <= 0 {
		return result
	}
	target, err := s.Store.Target(ctx, uid)
	if failed(err, ErrFollowTarget) {
		result.State = MissingTarget
		return result
	}
	if err != nil {
		result.State = TargetLookupFailed
		return result
	}
	count, rows, err := s.Store.List(ctx, target, viewer, token, fans, page, size)
	switch {
	case failed(err, ErrFollowPrivate):
		result.State = Private
	case err != nil:
		result.State = ReadFailed
	default:
		result.State, result.Count, result.Rows = Read, count, rows
	}
	return result
}
