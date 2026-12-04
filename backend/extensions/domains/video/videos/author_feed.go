package videos

import (
	"context"

	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

type AuthorFeedItem = persistence.AuthorFeedItem

type AuthorFeed interface {
	PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error)
}

func BindAuthorFeed(db dbconn.Connection) (feed AuthorFeed, err error) {
	return persistence.AuthorFeedReader{Database: db}, nil
}
