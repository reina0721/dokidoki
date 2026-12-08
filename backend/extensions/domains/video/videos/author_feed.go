package videos

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	persistence "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/store"
)

type AuthorFeedItem = persistence.AuthorFeedItem

type AuthorFeed interface {
	PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error)
	PageByAuthorsFiltered(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, page, pageSize int) ([]AuthorFeedItem, int64, error)
	CursorByAuthors(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error)
}

func BindAuthorFeed(st datastore.Store) (feed AuthorFeed, err error) {
	return persistence.AuthorFeedReader{Store: st}, nil
}
