package content

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/feed/api"
)

type Card = api.Card
type ContentPage = api.ContentPage
type Reader = api.Reader

type Following interface {
	FollowingAuthors(context.Context, string) ([]string, error)
}
type Groups interface {
	GroupAuthors(context.Context, string, string) ([]string, error)
}
