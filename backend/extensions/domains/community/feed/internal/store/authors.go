package store

import (
	"context"
)

type Following interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}
type Groups interface {
	GroupAuthors(context.Context, string, string) ([]string, error)
}

func (s *Feed) Authors(ctx context.Context, owner, group string) ([]string, error) {
	if group != "" {
		return s.Groups.GroupAuthors(ctx, owner, group)
	}
	return s.Following.FollowingAuthors(ctx, owner)
}
