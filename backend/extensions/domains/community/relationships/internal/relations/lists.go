package relations

import (
	"context"
	"errors"

	"github.com/reina0721/dokidoki/backend/extensions/domains/community/relationships/internal/store"
)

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
	if errors.Is(err, store.ErrFollowTarget) {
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
	Rows  []map[string]any
}

func (s *Feed) List(ctx context.Context, viewer, token string, uid, page, size int64, fans bool) Page {
	result := Page{State: InvalidPage, Fans: fans}
	if uid <= 0 || page <= 0 || size <= 0 {
		return result
	}
	target, err := s.Store.Target(ctx, uid)
	if errors.Is(err, store.ErrFollowTarget) {
		result.State = MissingTarget
		return result
	}
	if err != nil {
		result.State = TargetLookupFailed
		return result
	}
	count, rows, err := s.Store.List(ctx, target, viewer, token, fans, page, size)
	switch {
	case errors.Is(err, store.ErrFollowPrivate):
		result.State = Private
	case err != nil:
		result.State = ReadFailed
	default:
		result.State, result.Count, result.Rows = Read, count, rows
	}
	return result
}
