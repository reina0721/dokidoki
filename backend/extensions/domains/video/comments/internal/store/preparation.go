package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{ID: "video-comment", Order: 90, Suborder: 0, Ensure: func(ctx context.Context, connection dbconn.Connection) error {
		db := dbconn.Database(connection)
		indexes := dbconn.Adapters{}
		return EnsureCommentIndexes(indexes)(ctx, db)
	}}
}
