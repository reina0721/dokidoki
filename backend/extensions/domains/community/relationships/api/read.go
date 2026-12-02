package api

import (
	"context"
)

type Following interface {
	IsFollowing(context.Context, string, string) (bool, error)
}
type FeedAuthors interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}
