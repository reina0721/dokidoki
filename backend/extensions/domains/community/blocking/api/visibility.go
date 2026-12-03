//go:build !dokidoki_independent_store

package api

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Visibility supplies the native read fragments used before caller-owned pagination and counts.
type Visibility interface {
	BlockRelations(ctx context.Context, viewer, target string, targetUID int64) (blocked, byOther, hidden bool, err error)
	HomepageFilter(ctx context.Context, uid int64, hint string) (mongo.Pipeline, bson.M, error)
	DanmakuFilter(ctx context.Context, uid int64, hint string) (mongo.Pipeline, bson.M, error)
	CommentFilter(ctx context.Context, uuid, token string) (mongo.Pipeline, bson.M, error)
}
