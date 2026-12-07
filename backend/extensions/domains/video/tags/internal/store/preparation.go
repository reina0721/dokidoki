package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/docconn"
)

func Preparation() docconn.Preparation {
	return docconn.Preparation{ID: "video-tag", Order: 60, Suborder: 0, Ensure: func(ctx context.Context, connection docconn.Connection) error {
		db := docconn.Database(connection)
		indexes := docconn.Adapters{}
		return EnsureIndexes(indexes)(ctx, db)
	}}
}
