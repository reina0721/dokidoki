package store

import (
	"context"

	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
)

func Preparation() dbconn.Preparation {
	return dbconn.Preparation{
		ID:       "bookmarks",
		Order:    115,
		Suborder: 0,
		Ensure: func(ctx context.Context, connection dbconn.Connection) error {
			return EnsureIndexes(ctx, dbconn.Database(connection))
		},
	}
}
