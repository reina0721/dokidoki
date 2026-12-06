package store

import (
	"context"
	"errors"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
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
	Database dbconn.Connection
}

type authorFeedDoc struct {
	VideoUUID       string  `bson:"videoUuid"`
	VideoID         int64   `bson:"videoId"`
	Title           string  `bson:"title"`
	Cover           string  `bson:"image"`
	Description     string  `bson:"description"`
	Duration        float64 `bson:"duration"`
	UploadedAt      int64   `bson:"uploadDate"`
	EditedAt        int64   `bson:"editDateTime"`
	WatchedCount    int64   `bson:"watchedCount"`
	AuthorAccountID string  `bson:"uploaderUUID"`
	AuthorUID       int64   `bson:"uploaderId"`
}

func authorFeedProjection() bson.M {
	return bson.M{
		"_id":          0,
		"videoUuid":    1,
		"videoId":      1,
		"title":        1,
		"image":        1,
		"description":  1,
		"duration":     1,
		"uploadDate":   1,
		"editDateTime": 1,
		"watchedCount": 1,
		"uploaderUUID": 1,
		"uploaderId":   1,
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

func authorFeedFilter(authorAccountIDs []string, excludedTagIDs []int64, now int64) bson.M {
	clauses := bson.A{
		bson.M{"$or": bson.A{
			bson.M{"uploaderUUID": bson.M{"$in": authorAccountIDs}},
			bson.M{"acceptedParticipantAccountIds": bson.M{"$in": authorAccountIDs}},
		}},
		publishedStatusFilter(),
		bson.M{"$or": bson.A{
			bson.M{"visibility": bson.M{"$exists": false}},
			bson.M{"visibility": ""},
			bson.M{"visibility": "public"},
			bson.M{"visibility": "followers_only"},
		}},
		activeStoryFilter(now),
	}
	if len(excludedTagIDs) > 0 {
		clauses = append(clauses, bson.M{"tagIds": bson.M{"$nin": excludedTagIDs}})
	}
	return bson.M{"$and": clauses}
}

func (r AuthorFeedReader) PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	return r.PageByAuthorsFiltered(ctx, authorAccountIDs, nil, page, pageSize)
}

func (r AuthorFeedReader) PageByAuthorsFiltered(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	if len(authorAccountIDs) == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	db := dbconn.Database(r.Database)
	if db == nil {
		return nil, 0, errors.New("videos database unavailable")
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := authorFeedFilter(authorAccountIDs, excludedTagIDs, time.Now().UnixMilli())
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetProjection(authorFeedProjection()).
		SetSort(bson.D{{Key: "uploadDate", Value: -1}, {Key: "videoId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []authorFeedDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
	return mapAuthorFeedDocs(docs), total, nil
}

func (r AuthorFeedReader) CursorByAuthors(ctx context.Context, authorAccountIDs []string, excludedTagIDs []int64, beforeUploadDate, beforeVideoID int64, hasCursor bool, limit int) ([]AuthorFeedItem, bool, error) {
	if len(authorAccountIDs) == 0 || limit <= 0 {
		return []AuthorFeedItem{}, false, nil
	}
	db := dbconn.Database(r.Database)
	if db == nil {
		return nil, false, errors.New("videos database unavailable")
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.SecondaryPreferred()))
	filter := authorFeedFilter(authorAccountIDs, excludedTagIDs, time.Now().UnixMilli())
	if hasCursor {
		clauses := filter["$and"].(bson.A)
		clauses = append(clauses, bson.M{"$or": bson.A{
			bson.M{"uploadDate": bson.M{"$lt": beforeUploadDate}},
			bson.M{"uploadDate": beforeUploadDate, "videoId": bson.M{"$lt": beforeVideoID}},
		}})
		filter["$and"] = clauses
	}
	cur, err := col.Find(ctx, filter, options.Find().
		SetProjection(authorFeedProjection()).
		SetSort(bson.D{{Key: "uploadDate", Value: -1}, {Key: "videoId", Value: -1}}).
		SetLimit(int64(limit)+1))
	if err != nil {
		return nil, false, err
	}
	defer cur.Close(ctx)
	var docs []authorFeedDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, false, err
	}
	hasMore := len(docs) > limit
	if hasMore {
		docs = docs[:limit]
	}
	return mapAuthorFeedDocs(docs), hasMore, nil
}
