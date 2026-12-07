package videos

import (
	"context"

	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

type AuthorFeedItem = persistence.AuthorFeedItem

type AuthorFeed interface {
	PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error)
	PageByAuthorsFiltered(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, page, pageSize int) ([]AuthorFeedItem, int64, error)
	CursorByAuthors(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error)
}

func BindAuthorFeed(db docconn.Connection) (feed AuthorFeed, err error) {
	return persistence.AuthorFeedReader{Database: db}, nil
}
