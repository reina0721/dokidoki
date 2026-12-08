package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/content"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/shortcode"
)

// AuthorFeedItem is the unnamed struct alias exposed via videos.author-feed@1
// so community/feed stays 100% DB-free with zero cross-domain Go imports.
type AuthorFeedItem = struct {
	VideoUUID       string
	VideoID         int64
	Title           string
	Cover           string
	Description     string
	Duration        float64
	UploadedAt      int64
	EditedAt        int64
	WatchedCount    int64
	AuthorAccountID string
	AuthorUID       int64
}

type AuthorFeedReader struct {
	Store datastore.Store
}

type authorFeedDoc struct {
	VideoUUID       string  `store:"videoUuid"`
	VideoID         int64   `store:"videoId"`
	Title           string  `store:"title"`
	Cover           string  `store:"image"`
	Description     string  `store:"description"`
	Duration        float64 `store:"duration"`
	UploadedAt      int64   `store:"uploadDate"`
	EditedAt        int64   `store:"editDateTime"`
	WatchedCount    int64   `store:"watchedCount"`
	AuthorAccountID string  `store:"uploaderUUID"`
	AuthorUID       int64   `store:"uploaderId"`
}

func authorFeedProjection() []string {
	return []string{
		"videoUuid",
		"videoId",
		"title",
		"image",
		"description",
		"duration",
		"uploadDate",
		"editDateTime",
		"watchedCount",
		"uploaderUUID",
		"uploaderId",
	}
}

func mapAuthorFeedDocs(docs []authorFeedDoc) []AuthorFeedItem {
	out := make([]AuthorFeedItem, 0, len(docs))
	for _, d := range docs {
		out = append(out, AuthorFeedItem{
			VideoUUID:       d.VideoUUID,
			VideoID:         d.VideoID,
			Title:           d.Title,
			Cover:           d.Cover,
			Description:     d.Description,
			Duration:        d.Duration,
			UploadedAt:      d.UploadedAt,
			EditedAt:        d.EditedAt,
			WatchedCount:    d.WatchedCount,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
		})
	}
	return out
}

func authorFeedFilter(authorAccountIDs []string, excludedTagIDs []int64, now int64) datastore.Filter {
	clauses := []datastore.Filter{
		datastore.Or(
			datastore.In("uploaderUUID", authorAccountIDs),
			datastore.In("acceptedParticipantAccountIds", authorAccountIDs),
		),
		publishedStatusFilter(),
		datastore.Or(
			datastore.Exists("visibility", false),
			datastore.Eq("visibility", ""),
			datastore.Eq("visibility", "public"),
			datastore.Eq("visibility", "followers_only"),
		),
		activeStoryFilter(now),
	}
	if len(excludedTagIDs) > 0 {
		clauses = append(clauses, datastore.Nin("tagIds", excludedTagIDs))
	}
	return datastore.And(clauses...)
}

func (r AuthorFeedReader) PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	return r.PageByAuthorsFiltered(ctx, authorAccountIDs, nil, page, pageSize)
}

func (r AuthorFeedReader) PageByAuthorsFiltered(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	if len(authorAccountIDs) == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	if r.Store == nil {
		return nil, 0, errors.New("videos datastore unavailable")
	}
	col := r.Store.Collection("videos")
	filter := authorFeedFilter(authorAccountIDs, excludedTagIDs, time.Now().UnixMilli())
	total, err := col.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	var docs []authorFeedDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Projection: authorFeedProjection(),
		Sort:       []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")},
		Skip:       skip,
		Limit:      int64(pageSize),
	}, &docs); err != nil {
		return nil, 0, err
	}
	return mapAuthorFeedDocs(docs), total, nil
}

func (r AuthorFeedReader) CursorByAuthors(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error) {
	if len(authorAccountIDs) == 0 || limit <= 0 {
		return []AuthorFeedItem{}, false, nil
	}
	if r.Store == nil {
		return nil, false, errors.New("videos datastore unavailable")
	}
	col := r.Store.Collection("videos")
	filter := authorFeedFilter(authorAccountIDs, excludedTagIDs, time.Now().UnixMilli())
	if hasCursor {
		filter = datastore.And(filter, datastore.Or(
			datastore.Lt("uploadDate", beforeUploadDate),
			datastore.And(datastore.Eq("uploadDate", beforeUploadDate), datastore.Lt("videoId", beforeVideoID)),
		))
	}
	var docs []authorFeedDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Projection: authorFeedProjection(),
		Sort:       []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId")},
		Limit:      int64(limit) + 1,
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	return mapAuthorFeedDocs(docs), hasMore, nil
}

// ListFeedVideos serves passive feed.sources@1 (Kind: "video") with deterministic
// (uploadDate DESC, videoId DESC, videoUuid DESC) cursor pagination.
func (s *VideoStore) ListFeedVideos(ctx context.Context, q content.FeedQuery, now int64) ([]content.FeedItem, bool, error) {
	if len(q.AuthorAccountIDs) == 0 {
		return []content.FeedItem{}, false, nil
	}
	st, err := s.requireStore()
	if err != nil {
		return nil, false, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if now <= 0 {
		now = s.nowMillis()
	}
	col := st.Collection("videos")
	filter := authorFeedFilter(q.AuthorAccountIDs, nil, now)
	if q.HasCursor {
		beforeID := strings.TrimSpace(q.BeforeID)
		if beforeID != "" {
			if vid, parseErr := strconv.ParseInt(beforeID, 10, 64); parseErr == nil && vid >= 0 {
				filter = datastore.And(filter, datastore.Or(
					datastore.Lt("uploadDate", q.BeforeCreatedAt),
					datastore.And(datastore.Eq("uploadDate", q.BeforeCreatedAt), datastore.Lt("videoId", vid)),
				))
			} else {
				filter = datastore.And(filter, datastore.Or(
					datastore.Lt("uploadDate", q.BeforeCreatedAt),
					datastore.And(datastore.Eq("uploadDate", q.BeforeCreatedAt), datastore.Lt("videoUuid", beforeID)),
				))
			}
		} else {
			filter = datastore.And(filter, datastore.Lt("uploadDate", q.BeforeCreatedAt))
		}
	}
	var docs []videoDoc
	if err := col.Find(ctx, filter, datastore.FindOptions{
		Sort:  []datastore.SortField{datastore.Desc("uploadDate"), datastore.Desc("videoId"), datastore.Desc("videoUuid")},
		Limit: int64(limit) + 1,
	}, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	out := make([]content.FeedItem, 0, len(docs))
	for _, d := range docs {
		id := d.VideoUUID
		if id == "" {
			id = strconv.FormatInt(d.VideoID, 10)
		}
		var sc string
		if d.VideoID > 0 {
			sc, _ = shortcode.Encode(d.VideoID)
		}
		partition := d.Partition
		if partition == "" {
			partition = d.Category
		}
		out = append(out, content.FeedItem{
			Kind:            "video",
			ID:              id,
			ShortCode:       sc,
			Title:           d.Title,
			Summary:         d.Description,
			CoverURL:        d.Cover,
			AuthorAccountID: d.AuthorAccountID,
			AuthorUID:       d.AuthorUID,
			Partition:       partition,
			CreatedAt:       d.UploadedAt,
			Extra: map[string]any{
				"videoUuid":    d.VideoUUID,
				"videoId":      d.VideoID,
				"duration":     d.Duration,
				"watchedCount": d.WatchedCount,
				"editedAt":     d.UpdatedAt,
				"category":     d.Category,
				"subPartition": d.SubPartition,
			},
		})
	}
	return out, hasMore, nil
}
