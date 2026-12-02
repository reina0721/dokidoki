package api

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var ErrNotFound = errors.New("video not found")

// FeedSource provides the public video match and card projection for the feed's single aggregation.
type FeedSource interface {
	VideoFeedSource(authors []string) (string, mongo.Pipeline, bson.M)
}

type HistorySource interface {
	HistoryLookup() bson.M
}

// PostingAuthor identifies the uploader for the discussion policy, including pending videos.
type PostingAuthor interface {
	PostingAuthor(ctx context.Context, videoID float64) (string, error)
}
