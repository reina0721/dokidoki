package store

import (
	"context"
	"errors"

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

func (r AuthorFeedReader) PageByAuthors(ctx context.Context, authorAccountIDs []string, page, pageSize int) ([]AuthorFeedItem, int64, error) {
	if len(authorAccountIDs) == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	db := dbconn.Database(r.Database)
	if db == nil {
		return nil, 0, errors.New("videos database unavailable")
	}
	col := db.Collection("videos", options.Collection().SetReadPreference(readpref.Primary()))
	filter := bson.M{
		"uploaderUUID":  bson.M{"$in": authorAccountIDs},
		"pendingReview": false,
	}
	total, err := col.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []AuthorFeedItem{}, 0, nil
	}
	skip := int64((page - 1) * pageSize)
	cur, err := col.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "uploadDate", Value: -1}, {Key: "videoId", Value: -1}}).
		SetSkip(skip).
		SetLimit(int64(pageSize)))
	if err != nil {
		return nil, 0, err
	}
	defer cur.Close(ctx)
	var docs []struct {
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
	if err := cur.All(ctx, &docs); err != nil {
		return nil, 0, err
	}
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
	return out, total, nil
}
