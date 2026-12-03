//go:build !dokidoki_independent_store

package api

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Projection exposes only the profile reads used by roles, feeds, history and video.
// Join stages leave ordering, pagination and missing-row decisions to the query owner.
type Projection interface {
	RBACInfoProjection() mongo.Pipeline
	LookupByUUID(localField, alias string) bson.M
	LookupByUID(localField, alias string) bson.M
	PendingUploaderLookup() bson.M
	CommentSender(context.Context, int64) (map[string]any, error)
	CheckUploader(context.Context, string) error
}
