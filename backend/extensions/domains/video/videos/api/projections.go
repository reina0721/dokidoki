//go:build !dokidoki_independent_store

package api

import (
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// FeedSource provides the public video match and card projection for the feed's single aggregation.
type FeedSource interface {
	VideoFeedSource(authors []string) (string, mongo.Pipeline, bson.M)
}

type HistorySource interface {
	HistoryLookup() bson.M
}
